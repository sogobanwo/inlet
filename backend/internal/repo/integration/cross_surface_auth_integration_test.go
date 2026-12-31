//go:build integration

package repo_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// TestCrossSurfaceAuth_RealAdminSessionNeverMatchesAPIKeyLookup and its
// mirror below are the rigorous version of the earlier fake-based cross-
// surface test: real rows in real, structurally separate tables
// (admin_sessions vs api_keys), each tried against the OTHER surface's
// real lookup query — not simulated. Proves separation by construction,
// not by two independent mocks each claiming to agree.
func TestCrossSurfaceAuth_RealAdminSessionNeverMatchesAPIKeyLookup(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)

	// Set a real password + log in for real, producing a genuine session
	// token hash the same way production does.
	rawPassword := "correct horse battery staple 42"
	hashed, err := bcryptHash(rawPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if _, err := db.Exec(`UPDATE admin_users SET password_hash = $1 WHERE id = $2`, hashed, adminID); err != nil {
		t.Fatalf("set password: %v", err)
	}
	var email string
	if err := db.QueryRow(`SELECT email FROM admin_users WHERE id = $1`, adminID).Scan(&email); err != nil {
		t.Fatalf("lookup email: %v", err)
	}

	svc := usecase.NewAdminService(pg, pg, usecase.Emails{}, testLogger())
	codeToken, err := svc.Login(context.Background(), email, rawPassword)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	sessionToken, err := svc.ConfirmLogin(context.Background(), codeToken, emailedCode(t, db, email))
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	// Try the REAL session token hash against the REAL APIKeyLookup query.
	sum := sha256.Sum256([]byte(sessionToken))
	hashHex := hex.EncodeToString(sum[:])
	_, _, found, err := pg.APIKeyLookup(context.Background(), hashHex)
	if err != nil {
		t.Fatalf("APIKeyLookup: %v", err)
	}
	if found {
		t.Fatal("a real admin session token hash must NOT resolve via APIKeyLookup — the tables are meant to be structurally separate")
	}
}

func TestCrossSurfaceAuth_RealAPIKeyNeverMatchesAdminSessionLookup(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	tx, err := pg.BeginAdminMutationTx(context.Background())
	if err != nil {
		t.Fatalf("BeginAdminMutationTx: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	rawKey, _, err := tx.CreateAPIKey(context.Background(), meta, userID, "sandbox")
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Try the REAL API key hash against the REAL admin session lookup.
	sum := sha256.Sum256([]byte(rawKey))
	hashHex := hex.EncodeToString(sum[:])
	identity, err := pg.ValidateAdminSession(context.Background(), hashHex)
	if err != nil {
		t.Fatalf("ValidateAdminSession: %v", err)
	}
	if identity != nil {
		t.Fatal("a real customer API key hash must NOT resolve via ValidateAdminSession — the tables are meant to be structurally separate")
	}
}

func bcryptHash(raw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}
