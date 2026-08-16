//go:build integration

package repo_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
)

func TestCreateWebhookEndpoint_SecretShownOnceAndPlaintextForSigning(t *testing.T) {
	db := openTestDB(t)
	userID, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	endpoint, secret, err := pg.CreateWebhookEndpoint(context.Background(), userID, "sandbox", "https://example.test/hook")
	if err != nil {
		t.Fatalf("CreateWebhookEndpoint: %v", err)
	}
	if secret == "" || !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("expected a non-empty whsec_-prefixed secret, got %q", secret)
	}

	// Plaintext by design — the dispatcher needs the real value to compute
	// HMAC signatures (WHK-2), unlike API keys which are hash-only.
	var stored string
	if err := db.QueryRow(`SELECT signing_secret FROM webhook_endpoints WHERE id = $1`, endpoint.ID).Scan(&stored); err != nil {
		t.Fatalf("query stored secret: %v", err)
	}
	if stored != secret {
		t.Fatalf("expected the stored secret to match the returned raw secret exactly, got stored=%q returned=%q", stored, secret)
	}
}

func TestCreateWebhookEndpoint_RejectsNonHTTPS(t *testing.T) {
	db := openTestDB(t)
	userID, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	_, _, err := pg.CreateWebhookEndpoint(context.Background(), userID, "sandbox", "http://example.test/hook")
	if !errors.Is(err, repo.ErrInvalidWebhookURL) {
		t.Fatalf("expected ErrInvalidWebhookURL, got %v", err)
	}
}

func TestDeactivateWebhookEndpoint_Success(t *testing.T) {
	db := openTestDB(t)
	userID, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	endpoint, _, err := pg.CreateWebhookEndpoint(context.Background(), userID, "sandbox", "https://example.test/hook")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := pg.DeactivateWebhookEndpoint(context.Background(), endpoint.ID, userID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM webhook_endpoints WHERE id = $1`, endpoint.ID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if active {
		t.Fatal("expected inactive after deactivation")
	}
}

func TestDeactivateWebhookEndpoint_CrossTenant_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	userA, _ := seedSecondWalletUser(t, db)
	userB, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	endpoint, _, err := pg.CreateWebhookEndpoint(context.Background(), userA, "sandbox", "https://example.test/hook")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	err = pg.DeactivateWebhookEndpoint(context.Background(), endpoint.ID, userB)
	if !errors.Is(err, repo.ErrWebhookEndpointNotFound) {
		t.Fatalf("expected ErrWebhookEndpointNotFound for cross-tenant deactivate, got %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM webhook_endpoints WHERE id = $1`, endpoint.ID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !active {
		t.Fatal("cross-tenant deactivate must not have actually deactivated the endpoint")
	}
}

func TestDeactivateWebhookEndpoint_Nonexistent_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	userID, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	err := pg.DeactivateWebhookEndpoint(context.Background(), "00000000-0000-0000-0000-000000000000", userID)
	if !errors.Is(err, repo.ErrWebhookEndpointNotFound) {
		t.Fatalf("expected ErrWebhookEndpointNotFound, got %v", err)
	}
}

// TestWebhookEndpoint_EnvironmentIsolation_DeliveryScoping proves the
// actual point of adding the environment column: a sandbox endpoint must
// not fire for a production transfer's confirmation, even for the same
// user — same rigor as API-4's wallet-isolation test.
func TestWebhookEndpoint_EnvironmentIsolation_DeliveryScoping(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil) // fx.WalletID defaults to environment='sandbox'
	userID := seedUserForWallet(t, db, fx.WalletID)
	chain := chainName(t, db, fx.ChainID)
	pg := repo.NewPostgres(db)

	sandboxEndpoint, _, err := pg.CreateWebhookEndpoint(context.Background(), userID, "sandbox", "https://sandbox.example.test/hook")
	if err != nil {
		t.Fatalf("create sandbox endpoint: %v", err)
	}
	_, _, err = pg.CreateWebhookEndpoint(context.Background(), userID, "production", "https://prod.example.test/hook")
	if err != nil {
		t.Fatalf("create production endpoint: %v", err)
	}

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, "sandbox", chain)
	if err != nil {
		t.Fatalf("create route: %v", err)
	}

	endpointIDs, err := pg.ActiveEndpointsForDepositRoute(context.Background(), route.ID)
	if err != nil {
		t.Fatalf("ActiveEndpointsForDepositRoute: %v", err)
	}
	if len(endpointIDs) != 1 || endpointIDs[0] != sandboxEndpoint.ID {
		t.Fatalf("expected only the sandbox endpoint for a sandbox route, got %v", endpointIDs)
	}
}
