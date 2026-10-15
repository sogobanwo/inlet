//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func seedAdminUser(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	email := fmt.Sprintf("seed-admin-%s@inlet.fi", uuid.NewString()[:8])
	err := db.QueryRow(`
		INSERT INTO admin_users (email, display_name, password_hash, role, active)
		VALUES ($1, 'Seed Admin', '$2a$10$abcdefghijklmnopqrstuu', 'superadmin', true)
		RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("seed admin user: %v", err)
	}
	return id
}

func TestAdminMutationTx_CreateThenCommit_RowAndAuditBothPersist(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	accountID, err := tx.CreateMonitoredAccount(context.Background(), meta, fx.ChainID, "GNEWACCOUNT000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatalf("CreateMonitoredAccount: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM monitored_accounts WHERE id = $1`, accountID).Scan(&active); err != nil {
		t.Fatalf("expected account row: %v", err)
	}
	if !active {
		t.Fatal("expected new account to be active")
	}

	var auditCount int
	if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1 AND action = 'monitored_account.create'`, accountID).Scan(&auditCount); err != nil {
		t.Fatalf("query audit log: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("expected exactly 1 audit row, got %d", auditCount)
	}
}

func TestAdminMutationTx_DuplicateAddress_CleanError(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	addr := "GDUPLICATE00000000000000000000000000000000000000000000000"

	tx1, _ := pg.BeginAdminMutationTx(context.Background())
	if _, err := tx1.CreateMonitoredAccount(context.Background(), meta, fx.ChainID, addr); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx2.Rollback()
	_, err := tx2.CreateMonitoredAccount(context.Background(), meta, fx.ChainID, addr)
	if !errors.Is(err, usecase.ErrDuplicateAddress) {
		t.Fatalf("expected ErrDuplicateAddress, got %v", err)
	}
}

// TestAdminMutationTx_AuditFailure_RollsBackMutationToo is the real proof
// the atomicity fix works: force the audit-log insert to fail (invalid
// admin id) AFTER the account insert succeeded within the same
// transaction, and confirm NEITHER row exists once rolled back  this is
// exactly what the old AdminAudit middleware could never guarantee.
func TestAdminMutationTx_AuditFailure_RollsBackMutationToo(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	badMeta := usecase.AdminMutationMeta{AdminUserID: "not-a-uuid", IPAddress: "203.0.113.5:1234"}
	addr := "GROLLEDBACK000000000000000000000000000000000000000000000"

	_, err := tx.CreateMonitoredAccount(context.Background(), badMeta, fx.ChainID, addr)
	if err == nil {
		t.Fatal("expected an error from the invalid admin id in the audit write")
	}
	_ = tx.Rollback()

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM monitored_accounts WHERE address = $1`, addr).Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 0 {
		t.Fatal("expected the account insert to be rolled back along with the failed audit write")
	}
}

func TestAdminMutationTx_DeactivateNonexistent_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx.Rollback()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	err := tx.DeactivateMonitoredAccount(context.Background(), meta, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, usecase.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

// TestAdminMutationTx_MutationFailure_LeavesNoAuditRow is the reverse
// direction of TestAdminMutationTx_AuditFailure_RollsBackMutationToo
// (ING-8): a failed MUTATION (duplicate address) must also leave zero
// audit rows behind, not just prove the audit-failure direction.
func TestAdminMutationTx_MutationFailure_LeavesNoAuditRow(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	// Must seed/use a valid UUID chain ID to satisfy foreign key / UUID validation
	fx := seedFixture(t, db, false, nil, nil)
	address := "0x" + uuid.NewString()[:16]

	tx1, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 1: %v", err)
	}
	defer tx1.Rollback()

	// 1. First attempt succeeds
	accountID, err := tx1.CreateMonitoredAccount(context.Background(), meta, fx.ChainID, address)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit 1: %v", err)
	}

	// 2. Second attempt fails due to unique constraint on duplicate address
	tx2, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx 2: %v", err)
	}
	defer tx2.Rollback()

	_, err = tx2.CreateMonitoredAccount(context.Background(), meta, fx.ChainID, address)
	if err == nil {
		t.Fatal("expected error on duplicate address, got nil")
	}
	_ = tx2.Rollback()

	// 3. Assert audit row count specifically for this accountID
	var auditCount int
	err = db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1`, accountID).Scan(&auditCount)
	if err != nil {
		t.Fatalf("query audit count: %v", err)
	}

	if auditCount != 1 {
		t.Fatalf("expected exactly 1 audit row (from the FIRST successful create only), got %d", auditCount)
	}
}
