//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// confirmFixture is a self-contained seed for confirmation-poller tests:
// a chain with a CONFIGURABLE confirmations_required (the shared fixture()
// helper hardcodes 1, which can't exercise threshold boundaries), plus one
// active webhook endpoint on the wallet's owning user.
type confirmFixture struct {
	ChainID            string
	MonitoredAccountID string
	AssetID            string
	UserID             string
	WalletID           string
	EndpointID         string
}

func seedConfirmationFixture(t *testing.T, db *sql.DB, confirmationsRequired int) confirmFixture {
	t.Helper()
	suffix := uuid.NewString()[:8]

	var chainID string
	err := db.QueryRow(`
		INSERT INTO chains (name, chain_type, rpc_endpoint, confirmations_required, supports_memo)
		VALUES ($1, 'classic-ledger', 'https://example.invalid', $2, true)
		RETURNING id`, "confchain-"+suffix, confirmationsRequired).Scan(&chainID)
	if err != nil {
		t.Fatalf("seed chain: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO chain_sync_status (chain_id, last_processed_height) VALUES ($1, 0)`, chainID); err != nil {
		t.Fatalf("seed chain_sync_status: %v", err)
	}

	var acctID string
	err = db.QueryRow(`INSERT INTO monitored_accounts (chain_id, address) VALUES ($1,$2) RETURNING id`,
		chainID, "GCONFACCT"+suffix).Scan(&acctID)
	if err != nil {
		t.Fatalf("seed account: %v", err)
	}

	var assetID string
	err = db.QueryRow(`INSERT INTO assets (chain_id, symbol, decimals) VALUES ($1,'XLM',7) RETURNING id`, chainID).Scan(&assetID)
	if err != nil {
		t.Fatalf("seed asset: %v", err)
	}

	var userID string
	err = db.QueryRow(`INSERT INTO users (email) VALUES ($1) RETURNING id`,
		fmt.Sprintf("confuser-%s@test.invalid", suffix)).Scan(&userID)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}

	var walletID string
	err = db.QueryRow(`INSERT INTO wallets (user_id) VALUES ($1) RETURNING id`, userID).Scan(&walletID)
	if err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	var endpointID string
	err = db.QueryRow(`
		INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ($1,$2,'whsec_test')
		RETURNING id`, userID, "https://client.test.invalid/hook").Scan(&endpointID)
	if err != nil {
		t.Fatalf("seed webhook endpoint: %v", err)
	}

	return confirmFixture{
		ChainID: chainID, MonitoredAccountID: acctID, AssetID: assetID,
		UserID: userID, WalletID: walletID, EndpointID: endpointID,
	}
}

func seedPendingTransaction(t *testing.T, db *sql.DB, cf confirmFixture, routeID *string, blockHeight int64, txHash string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id, tx_hash, event_index,
			from_address, to_address, amount_raw, status, block_height)
		VALUES ($1,$2,$3,$4,$5,0,$6,$7,$8,'pending',$9)
		RETURNING id`,
		cf.ChainID, cf.MonitoredAccountID, routeID, cf.AssetID, txHash,
		"GFROM0000000000000000000000000000000000000000000000000000",
		"GTO00000000000000000000000000000000000000000000000000000",
		"10000000", blockHeight).Scan(&id)
	if err != nil {
		t.Fatalf("seed pending transaction: %v", err)
	}
	return id
}

func setTip(t *testing.T, db *sql.DB, chainID string, height int64) {
	t.Helper()
	if _, err := db.Exec(`UPDATE chain_sync_status SET last_processed_height = $2 WHERE chain_id = $1`, chainID, height); err != nil {
		t.Fatalf("set tip: %v", err)
	}
}

func assertTxStatus(t *testing.T, db *sql.DB, txID, wantStatus string, wantConfirmations int) {
	t.Helper()
	var status string
	var confirmations int
	if err := db.QueryRow(`SELECT status, confirmations FROM transactions WHERE id = $1`, txID).Scan(&status, &confirmations); err != nil {
		t.Fatalf("query tx: %v", err)
	}
	if status != wantStatus || confirmations != wantConfirmations {
		t.Fatalf("got status=%s confirmations=%d, want status=%s confirmations=%d", status, confirmations, wantStatus, wantConfirmations)
	}
}

func webhookEventCount(t *testing.T, db *sql.DB, transactionID string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM webhook_events WHERE transaction_id = $1`, transactionID).Scan(&n); err != nil {
		t.Fatalf("count webhook_events: %v", err)
	}
	return n
}

// --- criterion 1: threshold boundary ---

func TestPollConfirmations_ThresholdBoundary(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 3)
	txID := seedPendingTransaction(t, db, cf, nil, 100, "boundarytx1")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())

	// tip=101 -> confirmations = 101-100+1 = 2, below required 3: stays pending.
	setTip(t, db, cf.ChainID, 101)
	if err := poller.PollChain(context.Background(), cf.ChainID, 3); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	assertTxStatus(t, db, txID, "pending", 2)

	// tip=102 -> confirmations = 102-100+1 = 3, meets required 3: confirms.
	setTip(t, db, cf.ChainID, 102)
	if err := poller.PollChain(context.Background(), cf.ChainID, 3); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	assertTxStatus(t, db, txID, "confirmed", 3)
}

// --- criterion 2: exactly one webhook, unrouted skips, fan-out ---

func TestPollConfirmations_ExactlyOneWebhookPerConfirmedRow(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "onewebhooktx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	assertTxStatus(t, db, txID, "confirmed", 1)
	if n := webhookEventCount(t, db, txID); n != 1 {
		t.Fatalf("expected exactly 1 webhook event, got %d", n)
	}
}

func TestPollConfirmations_UnroutedConfirmed_NoWebhook(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	txID := seedPendingTransaction(t, db, cf, nil, 50, "unroutedconftx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	// Status flip is unconditional (audit trail, FR-ING-2) even though
	// there's no wallet to notify.
	assertTxStatus(t, db, txID, "confirmed", 1)
	if n := webhookEventCount(t, db, txID); n != 0 {
		t.Fatalf("expected no webhook for an unrouted transfer, got %d", n)
	}
}

func TestPollConfirmations_FanOutToMultipleEndpoints(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1) // already has one active endpoint

	var secondEndpointID string
	err := db.QueryRow(`
		INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ($1,$2,'whsec_test2')
		RETURNING id`, cf.UserID, "https://client2.test.invalid/hook").Scan(&secondEndpointID)
	if err != nil {
		t.Fatalf("seed second endpoint: %v", err)
	}

	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "fanouttx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	if n := webhookEventCount(t, db, txID); n != 2 {
		t.Fatalf("expected 2 webhook events (fan-out), got %d", n)
	}

	var distinct int
	if err := db.QueryRow(`SELECT count(DISTINCT webhook_endpoint_id) FROM webhook_events WHERE transaction_id = $1`, txID).Scan(&distinct); err != nil {
		t.Fatalf("query distinct endpoints: %v", err)
	}
	if distinct != 2 {
		t.Fatalf("expected 2 distinct endpoints notified, got %d", distinct)
	}
}

// --- idempotency under poller races ---

// TestPollConfirmations_SequentialDoublePoll is the DETERMINISTIC half of
// the idempotency proof: polling an already-confirmed row a second time
// must not re-enqueue a webhook, regardless of timing.
func TestPollConfirmations_SequentialDoublePoll_ExactlyOnceWebhook(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "doublepolltx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain (1st): %v", err)
	}
	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain (2nd): %v", err)
	}

	assertTxStatus(t, db, txID, "confirmed", 1)
	if n := webhookEventCount(t, db, txID); n != 1 {
		t.Fatalf("expected exactly 1 webhook event after double-poll, got %d", n)
	}
}

// TestPollConfirmations_ConcurrentPollers is the BEST-EFFORT half: real
// goroutines racing against the same row. This complements, but does not
// replace, the sequential test above and the structural argument (Postgres
// re-checks WHERE status='pending' after acquiring the row lock under READ
// COMMITTED, so a row already flipped by a concurrent transaction simply
// stops matching) a concurrency test can pass even if a race existed and
// timing didn't happen to trigger it. It's corroborating evidence, not proof
// by itself.
func TestPollConfirmations_ConcurrentPollers_ExactlyOnceWebhook(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "concurrenttx")
	setTip(t, db, cf.ChainID, 50)

	const workers = 8
	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // release together to maximize real overlap
			if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
				errs <- err
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent PollChain: %v", err)
	}

	assertTxStatus(t, db, txID, "confirmed", 1)
	if n := webhookEventCount(t, db, txID); n != 1 {
		t.Fatalf("expected exactly 1 webhook event under %d concurrent pollers, got %d", workers, n)
	}
}
