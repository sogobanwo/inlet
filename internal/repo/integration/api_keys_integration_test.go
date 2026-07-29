//go:build integration

package repo_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func TestCreateAPIKey_StoresHashOnly(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	rawKey, keyID, err := tx.CreateAPIKey(context.Background(), meta, userID, "sandbox")
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if rawKey == "" {
		t.Fatal("expected a non-empty raw key")
	}

	var storedHash, env string
	if err := db.QueryRow(`SELECT key_hash, environment FROM api_keys WHERE id = $1`, keyID).Scan(&storedHash, &env); err != nil {
		t.Fatalf("query stored key: %v", err)
	}

	sum := sha256.Sum256([]byte(rawKey))
	wantHash := hex.EncodeToString(sum[:])
	if storedHash != wantHash {
		t.Fatalf("stored hash does not match sha256(rawKey): stored=%s want=%s", storedHash, wantHash)
	}
	if storedHash == rawKey {
		t.Fatal("the raw key itself must never be stored")
	}
	if env != "sandbox" {
		t.Fatalf("expected environment sandbox, got %s", env)
	}
}

func TestCreateAPIKey_AuditNeverContainsSecret(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	rawKey, keyID, err := tx.CreateAPIKey(context.Background(), meta, userID, "sandbox")
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var detail string
	if err := db.QueryRow(`SELECT detail::text FROM admin_audit_log WHERE entity_id = $1 AND action = 'api_key.create'`, keyID).Scan(&detail); err != nil {
		t.Fatalf("query audit detail: %v", err)
	}
	if strings.Contains(detail, rawKey) {
		t.Fatal("audit detail must never contain the raw key")
	}
	sum := sha256.Sum256([]byte(rawKey))
	hashHex := hex.EncodeToString(sum[:])
	if strings.Contains(detail, hashHex) {
		t.Fatal("audit detail must never contain the key hash either — it's still sensitive")
	}
}

// TestDeactivateAPIKey_RealAuthRejectsAfterRevocation proves revocation
// against the ACTUAL auth-lookup query (APIKeyLookup, the same one
// APIKeyAuth middleware uses in production) — not a fake asserting its own
// correctness.
func TestDeactivateAPIKey_RealAuthRejectsAfterRevocation(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	rawKey, keyID, err := tx.CreateAPIKey(context.Background(), meta, userID, "sandbox")
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	sum := sha256.Sum256([]byte(rawKey))
	hashHex := hex.EncodeToString(sum[:])

	gotUserID, env, found, err := pg.APIKeyLookup(context.Background(), hashHex)
	if err != nil {
		t.Fatalf("APIKeyLookup before revoke: %v", err)
	}
	if !found || gotUserID != userID || env != "sandbox" {
		t.Fatalf("expected key to resolve before revocation, got found=%v userID=%s env=%s", found, gotUserID, env)
	}

	tx2, _ := pg.BeginAdminMutationTx(context.Background())
	if err := tx2.DeactivateAPIKey(context.Background(), meta, keyID); err != nil {
		t.Fatalf("DeactivateAPIKey: %v", err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	_, _, found, err = pg.APIKeyLookup(context.Background(), hashHex)
	if err != nil {
		t.Fatalf("APIKeyLookup after revoke: %v", err)
	}
	if found {
		t.Fatal("expected a deactivated key's hash to no longer resolve via the real auth lookup")
	}
}

func TestDeactivateAPIKey_Nonexistent_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx.Rollback()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	err := tx.DeactivateAPIKey(context.Background(), meta, "00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, usecase.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCreateAPIKey_UnknownUser_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx.Rollback()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	_, _, err := tx.CreateAPIKey(context.Background(), meta, "00000000-0000-0000-0000-000000000000", "sandbox")
	if !errors.Is(err, usecase.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestCreateAPIKey_InvalidEnvironment_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	tx, _ := pg.BeginAdminMutationTx(context.Background())
	defer tx.Rollback()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	_, _, err := tx.CreateAPIKey(context.Background(), meta, userID, "staging")
	if !errors.Is(err, usecase.ErrInvalidEnvironment) {
		t.Fatalf("expected ErrInvalidEnvironment, got %v", err)
	}
}

// TestEnvironmentIsolation_RealQuery is API-4's central claim, proven
// against real Postgres rather than a fake's hardcoded branch: a sandbox
// identity must not see a production wallet belonging to the SAME user,
// and vice versa.
func TestEnvironmentIsolation_RealQuery(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	userID, _ := seedSecondWalletUser(t, db)

	sandboxWallet, err := pg.CreateWallet(context.Background(), userID, "sandbox", nil)
	if err != nil {
		t.Fatalf("create sandbox wallet: %v", err)
	}
	prodWallet, err := pg.CreateWallet(context.Background(), userID, "production", nil)
	if err != nil {
		t.Fatalf("create production wallet: %v", err)
	}

	got, err := pg.GetWalletForUser(context.Background(), sandboxWallet.ID, userID, "sandbox")
	if err != nil {
		t.Fatalf("get sandbox wallet as sandbox: %v", err)
	}
	if got == nil {
		t.Fatal("expected the sandbox wallet to be visible to a sandbox identity")
	}

	got, err = pg.GetWalletForUser(context.Background(), prodWallet.ID, userID, "sandbox")
	if err != nil {
		t.Fatalf("get production wallet as sandbox: %v", err)
	}
	if got != nil {
		t.Fatal("a sandbox identity must not be able to see a production wallet, even for the same user")
	}

	got, err = pg.GetWalletForUser(context.Background(), sandboxWallet.ID, userID, "production")
	if err != nil {
		t.Fatalf("get sandbox wallet as production: %v", err)
	}
	if got != nil {
		t.Fatal("a production identity must not be able to see a sandbox wallet, even for the same user")
	}
}

// TestEnvironmentIsolation_TransfersAlsoScoped proves isolation extends
// through the full transfers join chain, not just a direct wallet lookup.
func TestEnvironmentIsolation_TransfersAlsoScoped(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	fx := seedFixture(t, db, false, nil, nil) // fx.WalletID defaults to environment='sandbox'
	userID := seedUserForWallet(t, db, fx.WalletID)
	chain := chainName(t, db, fx.ChainID)

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, "sandbox", chain)
	if err != nil {
		t.Fatalf("create route: %v", err)
	}
	seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, &route.ID, "confirmed", "1000000", "")

	transfers, err := pg.ListTransfersForCustomer(context.Background(), entity.ListTransfersFilter{
		UserID: userID, Environment: "production", Limit: 10,
	})
	if err != nil {
		t.Fatalf("list as production: %v", err)
	}
	if len(transfers) != 0 {
		t.Fatalf("expected 0 transfers visible to a production identity for a sandbox wallet, got %d", len(transfers))
	}

	transfers, err = pg.ListTransfersForCustomer(context.Background(), entity.ListTransfersFilter{
		UserID: userID, Environment: "sandbox", Limit: 10,
	})
	if err != nil {
		t.Fatalf("list as sandbox: %v", err)
	}
	if len(transfers) != 1 {
		t.Fatalf("expected 1 transfer visible to the sandbox identity, got %d", len(transfers))
	}
}
