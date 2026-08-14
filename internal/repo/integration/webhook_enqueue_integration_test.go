//go:build integration

package repo_test

import (
	"bytes"
	"context"
	"database/sql"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// TestConfirmation_AtomicallyCreatesExactlyOnePendingEvent is WHK-1's first
// acceptance criterion, stated directly — a confirmation must produce
// exactly one webhook_events row, delivery_status='pending'.
func TestConfirmation_AtomicallyCreatesExactlyOnePendingEvent(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "atomiceventtx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}

	var count int
	var deliveryStatus string
	if err := db.QueryRow(`SELECT count(*), max(delivery_status) FROM webhook_events WHERE transaction_id = $1`, txID).Scan(&count, &deliveryStatus); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 webhook event, got %d", count)
	}
	if deliveryStatus != "pending" {
		t.Fatalf("expected delivery_status pending, got %s", deliveryStatus)
	}
}

// TestWebhookPayload_ByteCompare_SurvivesFurtherTransferMutation is WHK-1's
// second acceptance criterion: the queued payload's bytes must be
// unaffected by later mutations to the transfer it describes — proven by
// actually mutating the transfer after enqueue and byte-comparing.
func TestWebhookPayload_ByteCompare_SurvivesFurtherTransferMutation(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "byteexacttx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)

	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}

	var originalPayload []byte
	if err := db.QueryRow(`SELECT payload FROM webhook_events WHERE transaction_id = $1`, txID).Scan(&originalPayload); err != nil {
		t.Fatalf("query original payload: %v", err)
	}
	if len(originalPayload) == 0 {
		t.Fatal("expected a non-empty payload")
	}

	// Mutate the transfer AFTER enqueue — exactly the scenario FR-WHK-2
	// guards against. block_height/memo changing here simulates e.g. a
	// later reorg re-mine touching fields the original snapshot captured.
	if _, err := db.Exec(`UPDATE transactions SET memo_type = 'text', memo = 'mutated-after-enqueue', confirmations = confirmations + 5 WHERE id = $1`, txID); err != nil {
		t.Fatalf("mutate transfer: %v", err)
	}

	var currentPayload []byte
	if err := db.QueryRow(`SELECT payload FROM webhook_events WHERE transaction_id = $1`, txID).Scan(&currentPayload); err != nil {
		t.Fatalf("query current payload: %v", err)
	}

	if !bytes.Equal(originalPayload, currentPayload) {
		t.Fatalf("payload changed after transfer mutation:\noriginal: %s\ncurrent:  %s", originalPayload, currentPayload)
	}
}

// TestWebhookEventsPayload_TriggerBlocksDirectUpdate proves the structural
// guarantee: even a direct UPDATE ... SET payload against webhook_events
// itself is rejected, not just "nothing in application code happens to do
// this" — mirrors admin_audit_log's append-only trigger test pattern (T16).
func TestWebhookEventsPayload_TriggerBlocksDirectUpdate(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, "triggertx")

	pg := repo.NewPostgres(db)
	poller := usecase.NewConfirmationPoller(pg, pg, testLogger())
	setTip(t, db, cf.ChainID, 50)
	if err := poller.PollChain(context.Background(), cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}

	_, err := db.Exec(`UPDATE webhook_events SET payload = '{"tampered":true}' WHERE transaction_id = $1`, txID)
	if err == nil {
		t.Fatal("expected the trigger to reject a direct payload UPDATE")
	}

	// Confirm delivery-bookkeeping fields are UNAFFECTED by the trigger —
	// only payload is protected.
	_, err = db.Exec(`UPDATE webhook_events SET retry_count = retry_count + 1 WHERE transaction_id = $1`, txID)
	if err != nil {
		t.Fatalf("expected delivery-bookkeeping updates to remain allowed, got: %v", err)
	}
}

var _ = sql.ErrNoRows // keep database/sql referenced if no other use in this file
