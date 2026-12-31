//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

const fakeIssuer = "GFAKEISSUER"

// seedLookAlike makes the fixture's token one that anybody could have issued.
func seedLookAlike(t *testing.T, db *sql.DB, cf *confirmFixture) {
	t.Helper()
	if err := db.QueryRow(`INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
		VALUES ($1, 'USDC', $2, 7, false) RETURNING id`, cf.ChainID, fakeIssuer).Scan(&cf.AssetID); err != nil {
		t.Fatalf("seed look-alike asset: %v", err)
	}
}

func TestUnverifiedToken_IsNotAnnouncedUntilApproved(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	seedLookAlike(t, db, &cf)
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, nil, nil, true)
	hash := "lookalike-" + uuid.NewString()
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, hash)
	setTip(t, db, cf.ChainID, 50)

	if err := usecase.NewConfirmationPoller(pg, pg, testLogger()).PollChain(ctx, cf.ChainID, 1); err != nil {
		t.Fatalf("PollChain: %v", err)
	}
	assertTxStatus(t, db, txID, "confirmed", 1)
	if n := webhookCount(t, db, hash); n != 0 {
		t.Fatalf("a look-alike token was announced as confirmed (%d webhooks)", n)
	}

	var adminID string
	if err := db.QueryRow(`INSERT INTO admin_users (email, role) VALUES ($1, 'ops') RETURNING id`,
		"approver-"+uuid.NewString()[:8]+"@test.invalid").Scan(&adminID); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "127.0.0.1:1"}
	// Approve, withdraw, approve again: the deposit is announced once only.
	for _, approved := range []bool{true, false, true} {
		tx := adminTx(t, pg)
		if err := tx.SetAssetApproval(ctx, meta, cf.AssetID, approved); err != nil {
			t.Fatalf("SetAssetApproval(%v): %v", approved, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit: %v", err)
		}
		if n := webhookCount(t, db, hash); n != 1 {
			t.Fatalf("after approval=%v: want 1 webhook, got %d", approved, n)
		}
	}

	var payload []byte
	if err := db.QueryRow(`SELECT payload FROM webhook_events WHERE transaction_id = $1`, txID).Scan(&payload); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	var event struct {
		Data struct {
			Asset struct {
				Symbol string  `json:"symbol"`
				Issuer *string `json:"issuer"`
			} `json:"asset"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if a := event.Data.Asset; a.Symbol != "USDC" || a.Issuer == nil || *a.Issuer != fakeIssuer {
		t.Fatalf("webhook must name the token's issuer, got %s", payload)
	}

	var audits int
	if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1`, cf.AssetID).Scan(&audits); err != nil {
		t.Fatalf("count audit entries: %v", err)
	}
	if audits != 3 {
		t.Fatalf("want 3 audit entries, got %d", audits)
	}
}

func TestSetAssetApproval_UnknownToken(t *testing.T) {
	db := openTestDB(t)
	tx := adminTx(t, repo.NewPostgres(db))
	defer func() { _ = tx.Rollback() }()
	for _, id := range []string{uuid.NewString(), "not-an-id"} {
		if err := tx.SetAssetApproval(context.Background(), usecase.AdminMutationMeta{}, id, true); err != usecase.ErrNotFound {
			t.Fatalf("id %q: want ErrNotFound, got %v", id, err)
		}
	}
}

// Restarting the ingester must not undo a staff decision.
func TestEnsureVerifiedAsset_KeepsStaffDecision(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	pg := repo.NewPostgres(db)
	ensure := func() (active bool) {
		t.Helper()
		if err := pg.EnsureVerifiedAsset(context.Background(), cf.ChainID, "EURC", "GREAL", 7); err != nil {
			t.Fatalf("EnsureVerifiedAsset: %v", err)
		}
		if err := db.QueryRow(`SELECT active FROM assets WHERE chain_id = $1 AND symbol = 'EURC'`, cf.ChainID).Scan(&active); err != nil {
			t.Fatalf("read asset: %v", err)
		}
		return active
	}
	if !ensure() {
		t.Fatal("a known token must start verified")
	}
	if _, err := db.Exec(`UPDATE assets SET active = false WHERE chain_id = $1 AND symbol = 'EURC'`, cf.ChainID); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if ensure() {
		t.Fatal("a restart must not re-approve a token staff withdrew")
	}
}

func TestStaffConsoleLists(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	seedLookAlike(t, db, &cf)
	memo, memoType := "77001", "id"
	routeID := seedRoute(t, db, fixture{ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, WalletID: cf.WalletID}, &memoType, &memo, true)
	hash := "console-" + uuid.NewString()
	txID := seedPendingTransaction(t, db, cf, &routeID, 50, hash)

	transfers, err := pg.StaffTransfers(ctx, nil, &hash, 10, 0)
	if err != nil || len(transfers) != 1 {
		t.Fatalf("StaffTransfers: %d rows, err %v", len(transfers), err)
	}
	if got := transfers[0]; got.ID != txID || got.AssetVerified || !got.Routed || got.CustomerEmail == nil {
		t.Fatalf("unexpected transfer: %+v", got)
	}
	confirmed := "confirmed"
	if none, err := pg.StaffTransfers(ctx, &confirmed, &hash, 10, 0); err != nil || len(none) != 0 {
		t.Fatalf("status filter: %d rows, err %v", len(none), err)
	}

	for search, want := range map[string]int{"": 1, memo: 1, "CONFUSER": 1, "%": 0} {
		routes, err := pg.StaffRoutesForTransfer(ctx, txID, search)
		if err != nil || len(routes) != want {
			t.Fatalf("StaffRoutesForTransfer(%q): %d rows, err %v", search, len(routes), err)
		}
	}
	if _, err := pg.StaffAssets(ctx); err != nil {
		t.Fatalf("StaffAssets: %v", err)
	}
	if _, err := pg.StaffAddresses(ctx); err != nil {
		t.Fatalf("StaffAddresses: %v", err)
	}
	if _, err := pg.StaffAudit(ctx, 10, 0); err != nil {
		t.Fatalf("StaffAudit: %v", err)
	}
	if _, err := pg.StaffMembers(ctx); err != nil {
		t.Fatalf("StaffMembers: %v", err)
	}
	if _, err := pg.ListReconciliationQueue(ctx); err != nil {
		t.Fatalf("ListReconciliationQueue: %v", err)
	}
}
