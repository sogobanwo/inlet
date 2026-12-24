//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func seedUnroutedTransfer(t *testing.T, db *sql.DB, fx fixture) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`
		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
			from_address, to_address, amount_raw, status, memo_type, memo)
		VALUES ($1,$2,$3,$4,0,$5,$6,$7,'pending','id','9999')
		RETURNING id`,
		fx.ChainID, fx.MonitoredAccountID, fx.AssetID,
		"wrongmemotx"+uuidSuffixShort(), "GFROM0000000000000000000000000000000000000000000000000000",
		"GTO00000000000000000000000000000000000000000000000000000", "50000000").Scan(&id); err != nil {
		t.Fatalf("seed unrouted transfer: %v", err)
	}
	return id
}

func uuidSuffixShort() string {
	return uuid.NewString()[:8]
}

// --- Open ---

func TestOpenReconciliationCase_Success(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	defer tx.Rollback()

	caseID, err := tx.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("OpenReconciliationCase: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var status string
	if err := db.QueryRow(`SELECT status FROM reconciliation_cases WHERE id = $1`, caseID).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "open" {
		t.Fatalf("expected status open, got %s", status)
	}
}

func TestOpenReconciliationCase_DuplicateRejected(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	if _, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID); err != nil {
		t.Fatalf("first open: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	_, err = tx2.OpenReconciliationCase(context.Background(), meta, transferID)
	if !errors.Is(err, usecase.ErrDuplicateCase) {
		t.Fatalf("expected ErrDuplicateCase, got %v", err)
	}
}

func TestOpenReconciliationCase_AlreadyRoutedRejected(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
	if _, err := db.Exec(`UPDATE transactions SET deposit_route_id = $1 WHERE id = $2`, routeID, transferID); err != nil {
		t.Fatalf("route transfer: %v", err)
	}

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	defer tx.Rollback()

	_, err = tx.OpenReconciliationCase(context.Background(), meta, transferID)
	if !errors.Is(err, usecase.ErrTransferAlreadyRouted) {
		t.Fatalf("expected ErrTransferAlreadyRouted, got %v", err)
	}
}

// --- Full T14/T14b end-to-end flow: the actual acceptance criterion ---

func TestReconciliation_EndToEnd_WrongMemoToRoutedAndLeavesQueue(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	transferID := seedUnroutedTransfer(t, db, fx)

	// 1. Visible in the queue (T14) — before any case work.
	var queueCountBefore int
	if err := db.QueryRow(`SELECT count(*) FROM admin_v_reconciliation_queue WHERE transaction_id = $1`, transferID).Scan(&queueCountBefore); err != nil {
		t.Fatalf("query queue: %v", err)
	}
	if queueCountBefore != 1 {
		t.Fatalf("expected the wrong-memo transfer visible in the queue, got count=%d", queueCountBefore)
	}

	// 2. Open + assign.
	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.AssignReconciliationCase(context.Background(), meta, caseID, adminID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var statusAfterAssign string
	if err := db.QueryRow(`SELECT status FROM reconciliation_cases WHERE id = $1`, caseID).Scan(&statusAfterAssign); err != nil {
		t.Fatalf("query: %v", err)
	}
	if statusAfterAssign != "investigating" {
		t.Fatalf("expected investigating after assign, got %s", statusAfterAssign)
	}

	// 3. Resolve by routing (T14b path).
	realRouteID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	if err := tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, realRouteID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// 4. Case is terminal, resolver+timestamp set (T17, DB-enforced).
	var status string
	var resolvedBy sql.NullString
	var resolvedAt sql.NullTime
	if err := db.QueryRow(`SELECT status, resolved_by_admin_id, resolved_at FROM reconciliation_cases WHERE id = $1`, caseID).
		Scan(&status, &resolvedBy, &resolvedAt); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "resolved" || !resolvedBy.Valid || !resolvedAt.Valid {
		t.Fatalf("expected resolved with resolver+timestamp, got status=%s resolver.Valid=%v resolvedAt.Valid=%v", status, resolvedBy.Valid, resolvedAt.Valid)
	}

	// 5. Transfer is now routed.
	var routedID sql.NullString
	if err := db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE id = $1`, transferID).Scan(&routedID); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !routedID.Valid || routedID.String != realRouteID {
		t.Fatalf("expected transfer routed to %s, got %v", realRouteID, routedID)
	}

	// 6. It has LEFT the reconciliation queue — the actual end-to-end proof.
	var queueCountAfter int
	if err := db.QueryRow(`SELECT count(*) FROM admin_v_reconciliation_queue WHERE transaction_id = $1`, transferID).Scan(&queueCountAfter); err != nil {
		t.Fatalf("query queue after: %v", err)
	}
	if queueCountAfter != 0 {
		t.Fatalf("expected the transfer to have LEFT the reconciliation queue after routing, still found count=%d", queueCountAfter)
	}
}

func TestResolveReconciliationCase_WrongAccountRouteRejected(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	otherFx := seedFixture(t, db, false, nil, nil) // a DIFFERENT monitored account
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	transferID := seedUnroutedTransfer(t, db, fx)
	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// A route belonging to a DIFFERENT account than where the funds landed.
	wrongRouteID := seedRoute(t, db, fixture{ChainID: otherFx.ChainID, MonitoredAccountID: otherFx.MonitoredAccountID, WalletID: otherFx.WalletID}, nil, nil, true)

	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	err = tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, wrongRouteID)
	if !errors.Is(err, usecase.ErrInvalidDepositRoute) {
		t.Fatalf("expected ErrInvalidDepositRoute, got %v", err)
	}
}

// --- Write-off: never routes, note+resolver recorded, provable ---

func TestWriteOffReconciliationCase_NeverRoutesRecordsNoteAndResolver(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	const note = "customer confirmed this was sent to the wrong memo by mistake, no claim raised"
	if err := tx2.WriteOffReconciliationCase(context.Background(), meta, caseID, note); err != nil {
		t.Fatalf("write off: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var status, storedNote string
	var resolvedBy sql.NullString
	var resolvedAt sql.NullTime
	if err := db.QueryRow(`SELECT status, resolution_note, resolved_by_admin_id, resolved_at FROM reconciliation_cases WHERE id = $1`, caseID).
		Scan(&status, &storedNote, &resolvedBy, &resolvedAt); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "written_off" || storedNote != note || !resolvedBy.Valid || !resolvedAt.Valid {
		t.Fatalf("expected written_off with note+resolver+timestamp, got status=%s note=%q", status, storedNote)
	}

	// The transfer itself is NEVER routed.
	var routeID sql.NullString
	if err := db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE id = $1`, transferID).Scan(&routeID); err != nil {
		t.Fatalf("query: %v", err)
	}
	if routeID.Valid {
		t.Fatal("a written-off transfer must NEVER be routed")
	}
}

func TestWriteOffReconciliationCase_EmptyNoteRejected(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	err = tx2.WriteOffReconciliationCase(context.Background(), meta, caseID, "")
	if !errors.Is(err, usecase.ErrWriteOffNoteRequired) {
		t.Fatalf("expected ErrWriteOffNoteRequired, got %v", err)
	}
}

func TestReconciliationCase_AlreadyTerminal_RejectsFurtherActions(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.WriteOffReconciliationCase(context.Background(), meta, caseID, "closed"); err != nil {
		t.Fatalf("write off: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	if err := tx2.AssignReconciliationCase(context.Background(), meta, caseID, adminID); !errors.Is(err, usecase.ErrCaseAlreadyTerminal) {
		t.Fatalf("expected ErrCaseAlreadyTerminal on assign, got %v", err)
	}
}

// --- In-transaction audit proof for all four actions ---

func TestReconciliationActions_EachWritesAuditEntryInTransaction(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx1.AssignReconciliationCase(context.Background(), meta, caseID, adminID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	if err := tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, routeID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	for _, action := range []string{"reconciliation_case.open", "reconciliation_case.assign", "reconciliation_case.resolve_by_routing"} {
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1 AND action = $2`, caseID, action).Scan(&count); err != nil {
			t.Fatalf("query audit for %s: %v", action, err)
		}
		if count != 1 {
			t.Fatalf("expected exactly 1 audit row for action %s, got %d", action, count)
		}
	}
}

func TestReconciliationQueue_ShowsAgeAndClearsAfterRouting(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	transferID := seedUnroutedTransfer(t, db, fx)

	items, err := pg.ListReconciliationQueue(context.Background())
	if err != nil {
		t.Fatalf("ListReconciliationQueue: %v", err)
	}
	var found *entity.ReconciliationQueueItem
	for i := range items {
		if items[i].TransactionID == transferID {
			found = &items[i]
		}
	}
	if found == nil {
		t.Fatal("expected the unrouted transfer to be visible in the queue")
	}
	if found.AgeSeconds < 0 {
		t.Fatalf("expected a non-negative age, got %d", found.AgeSeconds)
	}
	if found.CaseID != nil {
		t.Fatal("expected no case yet — nothing has opened one")
	}

	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	defer tx.Rollback()

	caseID, err := tx.OpenReconciliationCase(context.Background(), meta, transferID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := tx.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, routeID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	itemsAfter, err := pg.ListReconciliationQueue(context.Background())
	if err != nil {
		t.Fatalf("ListReconciliationQueue after: %v", err)
	}
	for _, it := range itemsAfter {
		if it.TransactionID == transferID {
			t.Fatal("expected the routed transfer to have left the queue")
		}
	}
}

//
//func seedUnroutedTransfer(t *testing.T, db *sql.DB, fx fixture) string {
//	t.Helper()
//	var id string
//	if err := db.QueryRow(`
//		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
//			from_address, to_address, amount_raw, status, memo_type, memo)
//		VALUES ($1,$2,$3,$4,0,$5,$6,$7,'pending','id','9999')
//		RETURNING id`,
//		fx.ChainID, fx.MonitoredAccountID, fx.AssetID,
//		"wrongmemotx"+uuidSuffixShort(), "GFROM0000000000000000000000000000000000000000000000000000",
//		"GTO00000000000000000000000000000000000000000000000000000", "50000000").Scan(&id); err != nil {
//		t.Fatalf("seed unrouted transfer: %v", err)
//	}
//	return id
//}
//
//// func seedUnroutedTransfer(t *testing.T, db *sql.DB, fx fixture) string {
//// 	t.Helper()
//// 	var id string
//// 	if err := db.QueryRow(`
//// 		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
//// 			from_address, to_address, amount_raw, status, memo_type, memo)
//// 		VALUES ($1,$2,$3,$4,0,$5,$6,$7,'confirmed','id','9999')
//// 		RETURNING id`,
//// 		fx.ChainID, fx.MonitoredAccountID, fx.AssetID,
//// 		"wrongmemotx"+uuidSuffixShort(), "GFROM0000000000000000000000000000000000000000000000000000",
//// 		"GTO00000000000000000000000000000000000000000000000000000", "50000000").Scan(&id); err != nil {
//// 		t.Fatalf("seed unrouted transfer: %v", err)
//// 	}
//// 	return id
//// }
//
//func uuidSuffixShort() string {
//	return uuid.NewString()[:8]
//}
//
//// --- Open ---
//
//func TestOpenReconciliationCase_Success(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, err := tx.OpenReconciliationCase(context.Background(), meta, transferID)
//	if err != nil {
//		t.Fatalf("OpenReconciliationCase: %v", err)
//	}
//	if err := tx.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	var status string
//	if err := db.QueryRow(`SELECT status FROM reconciliation_cases WHERE id = $1`, caseID).Scan(&status); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if status != "open" {
//		t.Fatalf("expected status open, got %s", status)
//	}
//}
//
//func TestOpenReconciliationCase_DuplicateRejected(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	if _, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID); err != nil {
//		t.Fatalf("first open: %v", err)
//	}
//	if err := tx1.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	defer tx2.Rollback()
//	_, err := tx2.OpenReconciliationCase(context.Background(), meta, transferID)
//	if !errors.Is(err, usecase.ErrDuplicateCase) {
//		t.Fatalf("expected ErrDuplicateCase, got %v", err)
//	}
//}
//
//func TestOpenReconciliationCase_AlreadyRoutedRejected(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
//	if _, err := db.Exec(`UPDATE transactions SET deposit_route_id = $1 WHERE id = $2`, routeID, transferID); err != nil {
//		t.Fatalf("route transfer: %v", err)
//	}
//
//	tx, _ := pg.BeginAdminMutationTx(context.Background())
//	defer tx.Rollback()
//	_, err := tx.OpenReconciliationCase(context.Background(), meta, transferID)
//	if !errors.Is(err, usecase.ErrTransferAlreadyRouted) {
//		t.Fatalf("expected ErrTransferAlreadyRouted, got %v", err)
//	}
//}
//
//// --- Full T14/T14b end-to-end flow: the actual acceptance criterion ---
//
//func TestReconciliation_EndToEnd_WrongMemoToRoutedAndLeavesQueue(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	// 1. Visible in the queue (T14) — before any case work.
//	var queueCountBefore int
//	if err := db.QueryRow(`SELECT count(*) FROM admin_v_reconciliation_queue WHERE transaction_id = $1`, transferID).Scan(&queueCountBefore); err != nil {
//		t.Fatalf("query queue: %v", err)
//	}
//	if queueCountBefore != 1 {
//		t.Fatalf("expected the wrong-memo transfer visible in the queue, got count=%d", queueCountBefore)
//	}
//
//	// 2. Open + assign.
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	if err != nil {
//		t.Fatalf("open: %v", err)
//	}
//	if err := tx1.AssignReconciliationCase(context.Background(), meta, caseID, adminID); err != nil {
//		t.Fatalf("assign: %v", err)
//	}
//	if err := tx1.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	var statusAfterAssign string
//	if err := db.QueryRow(`SELECT status FROM reconciliation_cases WHERE id = $1`, caseID).Scan(&statusAfterAssign); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if statusAfterAssign != "investigating" {
//		t.Fatalf("expected investigating after assign, got %s", statusAfterAssign)
//	}
//
//	// 3. Resolve by routing (T14b path).
//	realRouteID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	if err := tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, realRouteID); err != nil {
//		t.Fatalf("resolve: %v", err)
//	}
//	if err := tx2.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	// 4. Case is terminal, resolver+timestamp set (T17, DB-enforced).
//	var status string
//	var resolvedBy sql.NullString
//	var resolvedAt sql.NullTime
//	if err := db.QueryRow(`SELECT status, resolved_by_admin_id, resolved_at FROM reconciliation_cases WHERE id = $1`, caseID).
//		Scan(&status, &resolvedBy, &resolvedAt); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if status != "resolved" || !resolvedBy.Valid || !resolvedAt.Valid {
//		t.Fatalf("expected resolved with resolver+timestamp, got status=%s resolver.Valid=%v resolvedAt.Valid=%v", status, resolvedBy.Valid, resolvedAt.Valid)
//	}
//
//	// 5. Transfer is now routed.
//	var routedID sql.NullString
//	if err := db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE id = $1`, transferID).Scan(&routedID); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if !routedID.Valid || routedID.String != realRouteID {
//		t.Fatalf("expected transfer routed to %s, got %v", realRouteID, routedID)
//	}
//
//	// 6. It has LEFT the reconciliation queue — the actual end-to-end proof.
//	var queueCountAfter int
//	if err := db.QueryRow(`SELECT count(*) FROM admin_v_reconciliation_queue WHERE transaction_id = $1`, transferID).Scan(&queueCountAfter); err != nil {
//		t.Fatalf("query queue after: %v", err)
//	}
//	if queueCountAfter != 0 {
//		t.Fatalf("expected the transfer to have LEFT the reconciliation queue after routing, still found count=%d", queueCountAfter)
//	}
//}
//
//func TestResolveReconciliationCase_WrongAccountRouteRejected(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	otherFx := seedFixture(t, db, false, nil, nil) // a DIFFERENT monitored account
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//
//	transferID := seedUnroutedTransfer(t, db, fx)
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, _ := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	_ = tx1.Commit()
//
//	// A route belonging to a DIFFERENT account than where the funds landed.
//	wrongRouteID := seedRoute(t, db, fixture{ChainID: otherFx.ChainID, MonitoredAccountID: otherFx.MonitoredAccountID, WalletID: otherFx.WalletID}, nil, nil, true)
//
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	defer tx2.Rollback()
//	err := tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, wrongRouteID)
//	if !errors.Is(err, usecase.ErrInvalidDepositRoute) {
//		t.Fatalf("expected ErrInvalidDepositRoute, got %v", err)
//	}
//}
//
//// --- Write-off: never routes, note+resolver recorded, provable ---
//
//func TestWriteOffReconciliationCase_NeverRoutesRecordsNoteAndResolver(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, _ := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	_ = tx1.Commit()
//
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	const note = "customer confirmed this was sent to the wrong memo by mistake, no claim raised"
//	if err := tx2.WriteOffReconciliationCase(context.Background(), meta, caseID, note); err != nil {
//		t.Fatalf("write off: %v", err)
//	}
//	if err := tx2.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	var status, storedNote string
//	var resolvedBy sql.NullString
//	var resolvedAt sql.NullTime
//	if err := db.QueryRow(`SELECT status, resolution_note, resolved_by_admin_id, resolved_at FROM reconciliation_cases WHERE id = $1`, caseID).
//		Scan(&status, &storedNote, &resolvedBy, &resolvedAt); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if status != "written_off" || storedNote != note || !resolvedBy.Valid || !resolvedAt.Valid {
//		t.Fatalf("expected written_off with note+resolver+timestamp, got status=%s note=%q", status, storedNote)
//	}
//
//	// The transfer itself is NEVER routed.
//	var routeID sql.NullString
//	if err := db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE id = $1`, transferID).Scan(&routeID); err != nil {
//		t.Fatalf("query: %v", err)
//	}
//	if routeID.Valid {
//		t.Fatal("a written-off transfer must NEVER be routed")
//	}
//}
//
//func TestWriteOffReconciliationCase_EmptyNoteRejected(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, _ := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	_ = tx1.Commit()
//
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	defer tx2.Rollback()
//	err := tx2.WriteOffReconciliationCase(context.Background(), meta, caseID, "")
//	if !errors.Is(err, usecase.ErrWriteOffNoteRequired) {
//		t.Fatalf("expected ErrWriteOffNoteRequired, got %v", err)
//	}
//}
//
//func TestReconciliationCase_AlreadyTerminal_RejectsFurtherActions(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, _ := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	if err := tx1.WriteOffReconciliationCase(context.Background(), meta, caseID, "closed"); err != nil {
//		t.Fatalf("write off: %v", err)
//	}
//	if err := tx1.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	defer tx2.Rollback()
//	if err := tx2.AssignReconciliationCase(context.Background(), meta, caseID, adminID); !errors.Is(err, usecase.ErrCaseAlreadyTerminal) {
//		t.Fatalf("expected ErrCaseAlreadyTerminal on assign, got %v", err)
//	}
//}
//
//// --- In-transaction audit proof for all four actions ---
//
//func TestReconciliationActions_EachWritesAuditEntryInTransaction(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	tx1, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, err := tx1.OpenReconciliationCase(context.Background(), meta, transferID)
//	if err != nil {
//		t.Fatalf("open: %v", err)
//	}
//	if err := tx1.AssignReconciliationCase(context.Background(), meta, caseID, adminID); err != nil {
//		t.Fatalf("assign: %v", err)
//	}
//	if err := tx1.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
//	tx2, _ := pg.BeginAdminMutationTx(context.Background())
//	if err := tx2.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, routeID); err != nil {
//		t.Fatalf("resolve: %v", err)
//	}
//	if err := tx2.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	for _, action := range []string{"reconciliation_case.open", "reconciliation_case.assign", "reconciliation_case.resolve_by_routing"} {
//		var count int
//		if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1 AND action = $2`, caseID, action).Scan(&count); err != nil {
//			t.Fatalf("query audit for %s: %v", action, err)
//		}
//		if count != 1 {
//			t.Fatalf("expected exactly 1 audit row for action %s, got %d", action, count)
//		}
//	}
//}
//
//func TestReconciliationQueue_ShowsAgeAndClearsAfterRouting(t *testing.T) {
//	db := openTestDB(t)
//	fx := seedFixture(t, db, false, nil, nil)
//	adminID := seedAdminUser(t, db)
//	pg := repo.NewPostgres(db)
//	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
//	transferID := seedUnroutedTransfer(t, db, fx)
//
//	items, err := pg.ListReconciliationQueue(context.Background())
//	if err != nil {
//		t.Fatalf("ListReconciliationQueue: %v", err)
//	}
//	var found *entity.ReconciliationQueueItem
//	for i := range items {
//		if items[i].TransactionID == transferID {
//			found = &items[i]
//		}
//	}
//	if found == nil {
//		t.Fatal("expected the unrouted transfer to be visible in the queue")
//	}
//	if found.AgeSeconds < 0 {
//		t.Fatalf("expected a non-negative age, got %d", found.AgeSeconds)
//	}
//	if found.CaseID != nil {
//		t.Fatal("expected no case yet — nothing has opened one")
//	}
//
//	routeID := seedRoute(t, db, fixture{ChainID: fx.ChainID, MonitoredAccountID: fx.MonitoredAccountID, WalletID: fx.WalletID}, nil, nil, true)
//	tx, _ := pg.BeginAdminMutationTx(context.Background())
//	caseID, _ := tx.OpenReconciliationCase(context.Background(), meta, transferID)
//	if err := tx.ResolveReconciliationCaseByRouting(context.Background(), meta, caseID, routeID); err != nil {
//		t.Fatalf("resolve: %v", err)
//	}
//	if err := tx.Commit(); err != nil {
//		t.Fatalf("commit: %v", err)
//	}
//
//	itemsAfter, err := pg.ListReconciliationQueue(context.Background())
//	if err != nil {
//		t.Fatalf("ListReconciliationQueue after: %v", err)
//	}
//	for _, it := range itemsAfter {
//		if it.TransactionID == transferID {
//			t.Fatal("expected the routed transfer to have left the queue")
//		}
//	}
//}
