package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// fakeAdminTxFactory wraps a fakeAdminMutationTx inside a beginner factory
type fakeAdminTxFactory struct {
	tx       *fakeAdminMutationTx
	beginErr error
}

func (f *fakeAdminTxFactory) BeginAdminMutationTx(_ context.Context) (usecase.AdminMutationTx, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}

// withCustomerIdentity injects CustomerIdentity into both Gin context and http.Request context
func withCustomerIdentity(c *gin.Context, id *CustomerIdentity) {
	c.Set(string(customerIdentityKey), id)
	ctx := context.WithValue(c.Request.Context(), customerIdentityKey, id)
	c.Request = c.Request.WithContext(ctx)
}

func TestCreateAPIKey_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tx := &fakeAdminMutationTx{
		createAPIKeyFn: func(ctx context.Context, meta usecase.AdminMutationMeta, userID, environment string) (string, string, error) {
			if environment != "sandbox" {
				t.Fatalf("expected sandbox, got %s", environment)
			}
			// Align returned values with test assertions
			return "inlet_sandbox_rawkey123", "key-id-1", nil
		},
	}

	h := &AdminHandlers{
		Tx: &fakeAdminTxFactory{tx: tx},
	}

	body, _ := json.Marshal(map[string]string{
		"user_id":     "550e8400-e29b-41d4-a716-446655440000",
		"environment": "sandbox",
	})

	c, rec := newGinTestContext("POST", "/admin/api-keys", body)
	c.Request.Header.Set("Content-Type", "application/json")
	withAdminIdentity(c, &usecase.AdminIdentity{})

	h.createAPIKey(c)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}

	var res map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &res)

	if res["key"] != "inlet_sandbox_rawkey123" {
		t.Errorf("expected raw key in response, got %s", res["key"])
	}
	if res["id"] != "key-id-1" {
		t.Errorf("expected id key-id-1, got %s", res["id"])
	}
}

func TestDeactivateAPIKey_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	deactivatedID := ""
	tx := &fakeAdminMutationTx{
		deactivateAPIKeyFn: func(ctx context.Context, meta usecase.AdminMutationMeta, keyID string) error {
			deactivatedID = keyID
			return nil
		},
	}

	h := &AdminHandlers{
		Tx: &fakeAdminTxFactory{tx: tx},
	}

	c, rec := newGinTestContext("DELETE", "/admin/api-keys/key-id-123", nil)
	// Bind path parameters so c.Param("id") or c.Param("key_id") resolves correctly
	c.Params = gin.Params{
		{Key: "id", Value: "key-id-123"},
		{Key: "key_id", Value: "key-id-123"},
	}
	withAdminIdentity(c, &usecase.AdminIdentity{})

	h.deactivateAPIKey(c)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 No Content, got %d: %s", rec.Code, rec.Body.String())
	}
	if deactivatedID != "key-id-123" {
		t.Errorf("expected key-id-123 to be deactivated, got %s", deactivatedID)
	}
}

func TestEnvironmentIsolation_SandboxKeyCannotAccessProdWallet(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := &fakeStore{
		getWalletFn: func(ctx context.Context, walletID, userID, environment string) (*entity.Wallet, error) {
			// Query is scoped by environment; a sandbox key searching for a production wallet returns nil (not found)
			if environment == "sandbox" && walletID == "prod-wallet-id" {
				return nil, nil
			}
			return &entity.Wallet{ID: walletID, UserID: userID, Environment: environment}, nil
		},
	}

	h := &Handlers{Store: store}

	c, rec := newGinTestContext("GET", "/v1/wallets/prod-wallet-id", nil)
	c.Params = gin.Params{{Key: "id", Value: "prod-wallet-id"}}
	withCustomerIdentity(c, &CustomerIdentity{
		UserID:      "user-123",
		Environment: "sandbox",
	})

	h.getWallet(c)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found due to data-layer environment isolation, got %d: %s", rec.Code, rec.Body.String())
	}
}
