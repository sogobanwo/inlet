package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
)

func init() { gin.SetMode(gin.TestMode) }

// fakeStore satisfies the Store interface for handler-level tests, no DB.
type fakeStore struct {
	createWalletFn              func(ctx context.Context, userID, environment string, label *string) (entity.Wallet, error)
	getWalletFn                 func(ctx context.Context, walletID, userID, environment string) (*entity.Wallet, error)
	createRouteFn               func(ctx context.Context, walletID, userID, environment, chain string) (entity.DepositRoute, error)
	getRouteFn                  func(ctx context.Context, routeID, userID, environment string) (entity.DepositRoute, error)
	deactivateFn                func(ctx context.Context, routeID, userID string) error
	listTransfersFn             func(ctx context.Context, filter entity.ListTransfersFilter) ([]entity.CustomerTransfer, error)
	getTransferFn               func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error)
	getTransferProofFn          func(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error)
	customerDailyVolumeFn       func(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error)
	createWebhookEndpointFn     func(ctx context.Context, userID, environment, url string) (entity.WebhookEndpoint, string, error)
	deactivateWebhookEndpointFn func(ctx context.Context, endpointID, userID string) error
}

func (f *fakeStore) CreateWallet(ctx context.Context, userID, environment string, label *string) (entity.Wallet, error) {
	if f.createWalletFn != nil {
		return f.createWalletFn(ctx, userID, environment, label)
	}
	return entity.Wallet{UserID: userID, Environment: environment}, nil
}

func (f *fakeStore) GetWalletForUser(ctx context.Context, walletID, userID, environment string) (*entity.Wallet, error) {
	if f.getWalletFn != nil {
		return f.getWalletFn(ctx, walletID, userID, environment)
	}
	return nil, nil
}

func (f *fakeStore) CreateDepositRoute(ctx context.Context, walletID, userID, environment, chain string) (entity.DepositRoute, error) {
	if f.createRouteFn != nil {
		return f.createRouteFn(ctx, walletID, userID, environment, chain)
	}
	return entity.DepositRoute{}, nil
}

func (f *fakeStore) GetDepositRoute(ctx context.Context, routeID, userID, environment string) (entity.DepositRoute, error) {
	if f.getRouteFn != nil {
		return f.getRouteFn(ctx, routeID, userID, environment)
	}
	return entity.DepositRoute{}, repo.ErrRouteNotFound
}

func (f *fakeStore) DeactivateDepositRoute(ctx context.Context, routeID, userID string) error {
	if f.deactivateFn != nil {
		return f.deactivateFn(ctx, routeID, userID)
	}
	return nil
}

func (f *fakeStore) ListTransfersForCustomer(ctx context.Context, filter entity.ListTransfersFilter) ([]entity.CustomerTransfer, error) {
	if f.listTransfersFn != nil {
		return f.listTransfersFn(ctx, filter)
	}
	return []entity.CustomerTransfer{}, nil
}

func (f *fakeStore) GetTransferForCustomer(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
	if f.getTransferFn != nil {
		return f.getTransferFn(ctx, transferID, userID, environment)
	}
	return nil, nil
}

func (f *fakeStore) GetTransferProof(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error) {
	if f.getTransferProofFn != nil {
		return f.getTransferProofFn(ctx, transferID, userID, environment)
	}
	return nil, nil
}

func (f *fakeStore) CustomerDailyVolume(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error) {
	if f.customerDailyVolumeFn != nil {
		return f.customerDailyVolumeFn(ctx, userID, environment)
	}
	return []entity.CustomerVolume{}, nil
}

func (f *fakeStore) CreateWebhookEndpoint(ctx context.Context, userID, environment, url string) (entity.WebhookEndpoint, string, error) {
	if f.createWebhookEndpointFn != nil {
		return f.createWebhookEndpointFn(ctx, userID, environment, url)
	}
	return entity.WebhookEndpoint{UserID: userID, Environment: environment, URL: url}, "whsec_testsecret", nil
}

func (f *fakeStore) DeactivateWebhookEndpoint(ctx context.Context, endpointID, userID string) error {
	if f.deactivateWebhookEndpointFn != nil {
		return f.deactivateWebhookEndpointFn(ctx, endpointID, userID)
	}
	return nil
}

// newTestContext builds a *gin.Context wired to a recorder, with an
// optional customer identity injected the same way AdminSessionAuth/
// APIKeyAuth attach it in production  via the request's context, not
// gin's own key/value map (see the fix in middleware.go).
func newTestContext(method, path string, body any, identity *CustomerIdentity, params gin.Params) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if identity != nil {
		req = req.WithContext(context.WithValue(req.Context(), customerIdentityKey, identity))
	}
	c.Request = req
	c.Params = params
	return c, rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return v
}

// --- createWallet ---

func TestCreateWallet_Success_Returns201(t *testing.T) {
	label := "Payroll"
	store := &fakeStore{createWalletFn: func(_ context.Context, userID, environment string, l *string) (entity.Wallet, error) {
		if userID != "user-1" || l == nil || *l != label {
			t.Fatalf("unexpected args: userID=%s label=%v", userID, l)
		}
		return entity.Wallet{ID: "wal-1", UserID: userID, Environment: environment, Label: l, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("POST", "/v1/wallets", createWalletRequest{Label: &label}, &CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, nil)
	h.createWallet(c)

	if rec.Code != 201 {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	resp := decodeJSON[walletResponse](t, rec)
	if resp.ID != "wal-1" || resp.Label == nil || *resp.Label != label {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestCreateWallet_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("POST", "/v1/wallets", createWalletRequest{}, nil, nil)
	h.createWallet(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateWallet_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{createWalletFn: func(context.Context, string, string, *string) (entity.Wallet, error) {
		return entity.Wallet{}, errors.New("db boom")
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("POST", "/v1/wallets", createWalletRequest{}, &CustomerIdentity{UserID: "u1", Environment: "sandbox"}, nil)
	h.createWallet(c)
	if rec.Code != 500 {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// --- getWallet ---

func TestGetWallet_Success_Returns200(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &fakeStore{getWalletFn: func(_ context.Context, walletID, userID, environment string) (*entity.Wallet, error) {
		if walletID != "wal-1" || userID != "user-1" {
			t.Fatalf("unexpected args: %s %s", walletID, userID)
		}
		return &entity.Wallet{ID: "wal-1", UserID: userID, Environment: environment, CreatedAt: created}, nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("GET", "/v1/wallets/wal-1", nil, &CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "wal-1"}})
	h.getWallet(c)

	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	resp := decodeJSON[walletResponse](t, rec)
	if resp.ID != "wal-1" {
		t.Fatalf("unexpected id: %s", resp.ID)
	}
}

// TestGetWallet_NotFoundOrCrossTenant_Returns404NotLeaked is the
// acceptance-criteria test: whether the wallet doesn't exist at all, or
// belongs to a different customer, GetWalletForUser returns nil either
// way (that's the whole point  see GetWalletForUser's own doc comment)
// and the handler must map BOTH to an identical 404, never a 403.
func TestGetWallet_NotFoundOrCrossTenant_Returns404NotLeaked(t *testing.T) {
	store := &fakeStore{getWalletFn: func(context.Context, string, string, string) (*entity.Wallet, error) {
		return nil, nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("GET", "/v1/wallets/someone-elses", nil, &CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "someone-elses"}})
	h.getWallet(c)

	if rec.Code != 404 {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestGetWallet_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("GET", "/v1/wallets/wal-1", nil, nil, gin.Params{{Key: "id", Value: "wal-1"}})
	h.getWallet(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestGetWallet_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{getWalletFn: func(context.Context, string, string, string) (*entity.Wallet, error) {
		return nil, errors.New("db boom")
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/wallets/wal-1", nil, &CustomerIdentity{UserID: "u1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "wal-1"}})
	h.getWallet(c)
	if rec.Code != 500 {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

var _ = repo.ErrWalletNotFound // keep repo import referenced if unused elsewhere in package build
