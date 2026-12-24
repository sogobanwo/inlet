//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func syncRow(t *testing.T, db *sql.DB, chainID string) (status string, lastErr sql.NullString, height int64) {
	t.Helper()
	if err := db.QueryRow(`SELECT sync_status, last_error, last_processed_height FROM chain_sync_status WHERE chain_id = $1`, chainID).
		Scan(&status, &lastErr, &height); err != nil {
		t.Fatalf("query chain_sync_status: %v", err)
	}
	return
}

func adminTx(t *testing.T, pg *repo.Postgres) usecase.AdminMutationTx {
	t.Helper()
	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	return tx
}

func advanceCursor(t *testing.T, pg *repo.Postgres, chainID string, height int64) {
	t.Helper()
	btx, err := pg.BeginBlockTx(context.Background())
	if err != nil {
		t.Fatalf("BeginBlockTx: %v", err)
	}
	if err := btx.AdvanceCursor(context.Background(), chainID, height, "hash"); err != nil {
		t.Fatalf("AdvanceCursor: %v", err)
	}
	if err := btx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestHaltResume_RoundTripWithAuditAndDiff(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: seedAdminUser(t, db), IPAddress: "203.0.113.5:1234"}

	tx := adminTx(t, pg)
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "node maintenance"); err != nil {
		t.Fatalf("HaltChain: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	status, lastErr, _ := syncRow(t, db, fx.ChainID)
	if status != "halted" || lastErr.String != "halted by admin: node maintenance" {
		t.Fatalf("expected halted with the reason visible, got %s / %q", status, lastErr.String)
	}

	tx = adminTx(t, pg)
	if err := tx.ResumeChain(context.Background(), meta, fx.ChainID); err != nil {
		t.Fatalf("ResumeChain: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	status, lastErr, _ = syncRow(t, db, fx.ChainID)
	if status != "healthy" || lastErr.Valid {
		t.Fatalf("expected healthy with last_error cleared, got %s / %+v", status, lastErr)
	}

	var reason, before, after string
	if err := db.QueryRow(`SELECT detail->>'reason', detail->'before'->>'sync_status', detail->'after'->>'sync_status'
		FROM admin_audit_log WHERE entity_id = $1 AND action = 'chain.halt'`, fx.ChainID).Scan(&reason, &before, &after); err != nil {
		t.Fatalf("expected a chain.halt audit row: %v", err)
	}
	if reason != "node maintenance" || before != "healthy" || after != "halted" {
		t.Fatalf("unexpected halt audit detail: %q %q %q", reason, before, after)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1 AND action = 'chain.resume'`, fx.ChainID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("expected exactly one chain.resume audit row, got %d (%v)", n, err)
	}
}

func TestHaltResume_Validation(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: seedAdminUser(t, db), IPAddress: "203.0.113.5:1234"}

	tx := adminTx(t, pg)
	defer tx.Rollback()
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "  "); !errors.Is(err, usecase.ErrHaltReasonRequired) {
		t.Fatalf("expected ErrHaltReasonRequired, got %v", err)
	}
	if err := tx.HaltChain(context.Background(), meta, "00000000-0000-0000-0000-000000000000", "x"); !errors.Is(err, usecase.ErrChainNotFound) {
		t.Fatalf("expected ErrChainNotFound, got %v", err)
	}
	if err := tx.ResumeChain(context.Background(), meta, fx.ChainID); !errors.Is(err, usecase.ErrChainNotHalted) {
		t.Fatalf("expected ErrChainNotHalted, got %v", err)
	}
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "first"); err != nil {
		t.Fatalf("first halt: %v", err)
	}
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "second"); !errors.Is(err, usecase.ErrChainAlreadyHalted) {
		t.Fatalf("expected ErrChainAlreadyHalted, got %v", err)
	}
}

// The bug this issue found: a block that was mid-flight when ops halted the
// chain commits via AdvanceCursor, which used to flip status back to healthy
// and silently undo the halt.
func TestAdvanceCursor_DoesNotOverwriteAHalt(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: seedAdminUser(t, db), IPAddress: "203.0.113.5:1234"}

	tx := adminTx(t, pg)
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "stop"); err != nil {
		t.Fatalf("halt: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	advanceCursor(t, pg, fx.ChainID, 10)

	status, lastErr, height := syncRow(t, db, fx.ChainID)
	if status != "halted" || lastErr.String != "halted by admin: stop" {
		t.Fatalf("an in-flight commit must not undo a halt, got %s / %q", status, lastErr.String)
	}
	if height != 10 {
		t.Fatalf("expected the in-flight block to still advance the cursor to 10, got %d", height)
	}
}

func TestRecordSyncError_LagsThenAdvanceHeals(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	if err := pg.RecordSyncError(context.Background(), fx.ChainID, "horizon timeout"); err != nil {
		t.Fatalf("RecordSyncError: %v", err)
	}
	status, lastErr, _ := syncRow(t, db, fx.ChainID)
	if status != "lagging" || lastErr.String != "horizon timeout" {
		t.Fatalf("expected lagging with the error visible, got %s / %q", status, lastErr.String)
	}

	advanceCursor(t, pg, fx.ChainID, 5)
	status, lastErr, _ = syncRow(t, db, fx.ChainID)
	if status != "healthy" || lastErr.Valid {
		t.Fatalf("expected a committed block to heal the chain, got %s / %+v", status, lastErr)
	}
}

func TestRecordSyncError_DoesNotClobberAHalt(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: seedAdminUser(t, db), IPAddress: "203.0.113.5:1234"}

	tx := adminTx(t, pg)
	if err := tx.HaltChain(context.Background(), meta, fx.ChainID, "stop"); err != nil {
		t.Fatalf("halt: %v", err)
	}
	_ = tx.Commit()

	if err := pg.RecordSyncError(context.Background(), fx.ChainID, "late error"); err != nil {
		t.Fatalf("RecordSyncError: %v", err)
	}
	status, lastErr, _ := syncRow(t, db, fx.ChainID)
	if status != "halted" || lastErr.String != "halted by admin: stop" {
		t.Fatalf("a recorded error must not replace a halt, got %s / %q", status, lastErr.String)
	}
}

// Why cursor_advanced_at exists: error writes bump updated_at, so a chain
// failing in a retry loop would look fresh if age were derived from it.
func TestChainHealth_CursorAgeIsNotResetByErrorWrites(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	if _, err := db.Exec(`UPDATE chain_sync_status SET cursor_advanced_at = now() - interval '1 hour' WHERE chain_id = $1`, fx.ChainID); err != nil {
		t.Fatalf("age the cursor: %v", err)
	}
	if err := pg.RecordSyncError(context.Background(), fx.ChainID, "still failing"); err != nil {
		t.Fatalf("RecordSyncError: %v", err)
	}

	items, err := pg.ListChainHealth(context.Background())
	if err != nil {
		t.Fatalf("ListChainHealth: %v", err)
	}
	for _, it := range items {
		if it.ChainID == fx.ChainID {
			if it.CursorAgeSeconds < 3500 {
				t.Fatalf("expected cursor age ~3600s despite the error write, got %d", it.CursorAgeSeconds)
			}
			if it.SyncStatus != "lagging" || it.LastError == nil || *it.LastError != "still failing" {
				t.Fatalf("expected last_error visible on the dashboard, got %s / %v", it.SyncStatus, it.LastError)
			}
			return
		}
	}
	t.Fatal("chain missing from ListChainHealth")
}

func TestChainHealth_ShowsBacklogCounts(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	seedUnroutedTransfer(t, db, fx)                 // pending + unrouted
	seedBulkTransactions(t, db, fx, 2, "confirmed") // confirmed + unrouted

	items, err := pg.ListChainHealth(context.Background())
	if err != nil {
		t.Fatalf("ListChainHealth: %v", err)
	}
	for _, it := range items {
		if it.ChainID == fx.ChainID {
			if it.PendingTransfers != 1 || it.UnroutedTransfers != 3 {
				t.Fatalf("expected pending=1 unrouted=3, got pending=%d unrouted=%d", it.PendingTransfers, it.UnroutedTransfers)
			}
			return
		}
	}
	t.Fatal("chain missing from ListChainHealth")
}

func TestWebhookHealth_ListsCountsAndOldestPendingAge(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	userID, _ := seedSecondWalletUser(t, db)
	endpointID, _ := seedWebhookEndpoint(t, db, userID, "https://example.test/hook", true)

	pendingID := seedWebhookEvent(t, db, endpointID)
	failedID := seedWebhookEvent(t, db, endpointID)
	if _, err := db.Exec(`UPDATE webhook_events SET delivery_status = 'failed' WHERE id = $1`, failedID); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	if _, err := db.Exec(`UPDATE webhook_events SET created_at = now() - interval '10 minutes' WHERE id = $1`, pendingID); err != nil {
		t.Fatalf("age the pending event: %v", err)
	}

	items, err := pg.ListWebhookHealth(context.Background())
	if err != nil {
		t.Fatalf("ListWebhookHealth: %v", err)
	}
	for _, it := range items {
		if it.EndpointID == endpointID {
			if it.Pending != 1 || it.Failed != 1 || it.Delivered != 0 {
				t.Fatalf("expected pending=1 failed=1 delivered=0, got %d/%d/%d", it.Pending, it.Failed, it.Delivered)
			}
			if it.OldestPendingAgeSeconds == nil || *it.OldestPendingAgeSeconds < 590 {
				t.Fatalf("expected an oldest-pending age of ~600s, got %v", it.OldestPendingAgeSeconds)
			}
			return
		}
	}
	t.Fatal("endpoint missing from ListWebhookHealth")
}
