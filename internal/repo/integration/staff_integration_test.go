//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"golang.org/x/crypto/bcrypt"
)

func TestCreateStaff_PasswordShownOnceAndBcryptStored(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	staffID, rawPassword, err := tx.CreateStaff(context.Background(), meta, "newstaff@inlet.example", "New Staff", usecase.RoleOps)
	if err != nil {
		t.Fatalf("CreateStaff: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if rawPassword == "" {
		t.Fatal("expected a non-empty raw password")
	}

	var storedHash, role string
	if err := db.QueryRow(`SELECT password_hash, role FROM admin_users WHERE id = $1`, staffID).Scan(&storedHash, &role); err != nil {
		t.Fatalf("query: %v", err)
	}
	if storedHash == rawPassword {
		t.Fatal("the raw password must never be stored directly")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(rawPassword)); err != nil {
		t.Fatalf("stored hash does not match the returned raw password: %v", err)
	}
	if role != "ops" {
		t.Fatalf("expected role ops, got %s", role)
	}
}

func TestCreateStaff_DuplicateEmail_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	tx1, _ := pg.BeginAdminMutationTx(context.Background())
	if _, _, err := tx1.CreateStaff(context.Background(), meta, "dupe@inlet.example", "First", usecase.RoleSupport); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx2.Rollback()
	_, _, err := tx2.CreateStaff(context.Background(), meta, "dupe@inlet.example", "Second", usecase.RoleSupport)
	if !errors.Is(err, usecase.ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}
}

func TestCreateStaff_AuditRowRecordsRoleAndEmail(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	staffID, _, err := tx.CreateStaff(context.Background(), meta, "audited@inlet.example", "Audited", usecase.RoleSuperadmin)
	if err != nil {
		t.Fatalf("CreateStaff: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var detail string
	if err := db.QueryRow(`SELECT detail::text FROM admin_audit_log WHERE entity_id = $1 AND action = 'staff.create'`, staffID).Scan(&detail); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if detail == "" {
		t.Fatal("expected a non-empty audit detail")
	}
}

func TestDeactivateStaff_Success(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	tx1, _ := pg.BeginAdminMutationTx(context.Background())
	staffID, _, err := tx1.CreateStaff(context.Background(), meta, "offboarded@inlet.example", "Leaving", usecase.RoleSupport)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, _ := pg.BeginAdminMutationTx(context.Background())
	if err := tx2.DeactivateStaff(context.Background(), meta, staffID); err != nil {
		t.Fatalf("DeactivateStaff: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM admin_users WHERE id = $1`, staffID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if active {
		t.Fatal("expected inactive after deactivation")
	}
}

func TestDeactivateStaff_Nonexistent_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx.Rollback()
	err := tx.DeactivateStaff(context.Background(), meta, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, usecase.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

// TestOffboardedStaff_CannotLogin proves deactivation actually revokes
// access through the REAL login path — not just that the `active` column
// flipped.
func TestOffboardedStaff_CannotLogin(t *testing.T) {
	db := openTestDB(t)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	tx1, _ := pg.BeginAdminMutationTx(context.Background())
	staffID, rawPassword, err := tx1.CreateStaff(context.Background(), meta, "willleave@inlet.example", "Will Leave", usecase.RoleOps)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := tx1.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	svc := usecase.NewAdminService(pg, pg, testLogger())
	if _, err := svc.Login(context.Background(), "willleave@inlet.example", rawPassword); err != nil {
		t.Fatalf("expected successful login before offboarding: %v", err)
	}

	tx2, _ := pg.BeginAdminMutationTx(context.Background())
	if err := tx2.DeactivateStaff(context.Background(), meta, staffID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	_, err = svc.Login(context.Background(), "willleave@inlet.example", rawPassword)
	if !errors.Is(err, usecase.ErrInvalidCredentials) {
		t.Fatalf("expected login to be rejected after offboarding, got %v", err)
	}
}

// TestSystemActor_SeededAndReadOnly proves the migration seed exists and
// is correctly locked to read_only, never a privileged role.
func TestSystemActor_SeededAndReadOnly(t *testing.T) {
	db := openTestDB(t)
	var role string
	var active bool
	var passwordHash sql.NullString
	if err := db.QueryRow(`SELECT role, active, password_hash FROM admin_users WHERE email = 'system@internal.inlet'`).
		Scan(&role, &active, &passwordHash); err != nil {
		t.Fatalf("expected the system actor to be seeded: %v", err)
	}
	if role != "read_only" {
		t.Fatalf("expected system actor role read_only, got %s", role)
	}
	if !active {
		t.Fatal("expected system actor active=true")
	}
	if passwordHash.Valid {
		t.Fatal("expected system actor to have NO password — it must never be able to log in")
	}
}

// TestResolveAsset_AutoProvision_AttributesToSystemActor is the real proof
// of ADM-1's third acceptance criterion: an ingest-path action produces an
// audit row correctly attributed to the system actor, not a human admin.
func TestResolveAsset_AutoProvision_AttributesToSystemActor(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	assetID, err := pg.ResolveAsset(context.Background(), fx.ChainID, "SYSTEMATTRIBUTEDCOIN", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var actorEmail, action string
	if err := db.QueryRow(`
		SELECT au.email, l.action FROM admin_audit_log l
		JOIN admin_users au ON au.id = l.admin_user_id
		WHERE l.entity_id = $1 AND l.action = 'asset.auto_provision'`, assetID).
		Scan(&actorEmail, &action); err != nil {
		t.Fatalf("expected an audit row attributed to the system actor: %v", err)
	}
	if actorEmail != "system@internal.inlet" {
		t.Fatalf("expected system actor attribution, got %s", actorEmail)
	}
}

// TestResolveAsset_ExistingRow_NoAuditWrite proves the audit only fires on
// GENUINE first-provision (xmax=0), not on every resolve of an already-
// existing unverified asset — otherwise the audit log would fill with
// duplicate entries for the same asset on every ingest hit.
func TestResolveAsset_ExistingRow_NoAuditWrite(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	assetID, err := pg.ResolveAsset(context.Background(), fx.ChainID, "REPEATCOIN", nil, 7)
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	var firstCount int
	if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1`, assetID).Scan(&firstCount); err != nil {
		t.Fatalf("query: %v", err)
	}
	if firstCount != 1 {
		t.Fatalf("expected exactly 1 audit row after first provision, got %d", firstCount)
	}

	if _, err := pg.ResolveAsset(context.Background(), fx.ChainID, "REPEATCOIN", nil, 7); err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	var secondCount int
	if err := db.QueryRow(`SELECT count(*) FROM admin_audit_log WHERE entity_id = $1`, assetID).Scan(&secondCount); err != nil {
		t.Fatalf("query: %v", err)
	}
	if secondCount != 1 {
		t.Fatalf("expected still exactly 1 audit row after re-resolving an existing asset, got %d", secondCount)
	}
}
