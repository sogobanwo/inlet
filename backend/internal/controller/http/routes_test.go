package http

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
)

func TestCreateDepositRoute_MissingChain_Returns400(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("POST", "/v1/wallets/wal-1/deposit-routes", createDepositRouteRequest{},
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "wal-1"}})
	h.createDepositRoute(c)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateDepositRoute_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("POST", "/v1/wallets/wal-1/deposit-routes", createDepositRouteRequest{Chain: "stellar"},
		nil, gin.Params{{Key: "id", Value: "wal-1"}})
	h.createDepositRoute(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateDepositRoute_Success_Returns201(t *testing.T) {
	memo := "1001"
	memoType := "id"
	store := &fakeStore{
		// Updated signature order: (ctx, walletID, userID, environment, chain)
		createRouteFn: func(_ context.Context, walletID, userID, environment, chain string) (entity.DepositRoute, error) {
			if walletID != "wal-1" || userID != "user-1" || environment != "sandbox" || chain != "stellar" {
				t.Fatalf("unexpected args: walletID=%s userID=%s env=%s chain=%s", walletID, userID, environment, chain)
			}
			return entity.DepositRoute{ID: "route-1", Address: "GADDR", MemoType: &memoType, Memo: &memo}, nil
		},
	}
	h := &Handlers{Store: store}

	c, rec := newTestContext("POST", "/v1/wallets/wal-1/deposit-routes", createDepositRouteRequest{Chain: "stellar"},
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "wal-1"}})
	h.createDepositRoute(c)

	if rec.Code != 201 {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	resp := decodeJSON[depositRouteResponse](t, rec)
	if resp.Address != "GADDR" || resp.Memo == nil || *resp.Memo != memo {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// errorMappingCase drives every repo.Err* -> HTTP status mapping in one
// table, so adding a new error case later is a one-line addition here.
func TestCreateDepositRoute_ErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"wallet not found", repo.ErrWalletNotFound, 404},
		{"unknown chain", repo.ErrChainNotFound, 400},
		{"memo not supported", repo.ErrMemoNotSupported, 400},
		{"no active account", repo.ErrNoActiveAccount, 500},
		{"memo allocation exhausted", repo.ErrMemoAllocationFailed, 503},
		{"unexpected error", errors.New("db boom"), 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{createRouteFn: func(context.Context, string, string, string, string) (entity.DepositRoute, error) {
				return entity.DepositRoute{}, tc.err
			}}
			h := &Handlers{Store: store}
			c, rec := newTestContext("POST", "/v1/wallets/wal-1/deposit-routes", createDepositRouteRequest{Chain: "stellar"},
				&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "wal-1"}})
			h.createDepositRoute(c)
			if rec.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestDeactivateDepositRoute_Success_Returns204(t *testing.T) {
	store := &fakeStore{deactivateFn: func(_ context.Context, routeID, userID string) error {
		if routeID != "route-1" || userID != "user-1" {
			t.Fatalf("unexpected args: %s %s", routeID, userID)
		}
		return nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("DELETE", "/v1/deposit-routes/route-1", nil,
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "route-1"}})
	h.deactivateDepositRoute(c)

	if rec.Code != 204 {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeactivateDepositRoute_NotFoundOrCrossTenant_Returns404(t *testing.T) {
	store := &fakeStore{deactivateFn: func(context.Context, string, string) error {
		return repo.ErrRouteNotFound
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("DELETE", "/v1/deposit-routes/route-1", nil,
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "route-1"}})
	h.deactivateDepositRoute(c)
	if rec.Code != 404 {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDeactivateDepositRoute_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("DELETE", "/v1/deposit-routes/route-1", nil, nil, gin.Params{{Key: "id", Value: "route-1"}})
	h.deactivateDepositRoute(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestGetDepositRoute(t *testing.T) {
	memo := "1001"
	h := &Handlers{Store: &fakeStore{getRouteFn: func(_ context.Context, routeID, userID, environment string) (entity.DepositRoute, error) {
		if routeID != "r-1" || userID != "user-1" || environment != "sandbox" {
			return entity.DepositRoute{}, repo.ErrRouteNotFound
		}
		return entity.DepositRoute{ID: routeID, WalletID: "wal-1", Address: "GABC", Memo: &memo, Active: true}, nil
	}}}
	owner := &CustomerIdentity{UserID: "user-1", Environment: "sandbox"}
	stranger := &CustomerIdentity{UserID: "user-2", Environment: "sandbox"}
	for _, tc := range []struct {
		name string
		id   *CustomerIdentity
		want int
	}{{"owner", owner, 200}, {"another customer", stranger, 404}, {"signed out", nil, 401}} {
		c, rec := newTestContext("GET", "/v1/deposit-routes/r-1", nil, tc.id, gin.Params{{Key: "id", Value: "r-1"}})
		h.getDepositRoute(c)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, rec.Code, tc.want)
		}
		if tc.want == 200 && !strings.Contains(rec.Body.String(), `"memo":"1001"`) {
			t.Errorf("%s: memo missing from %s", tc.name, rec.Body.String())
		}
	}
}
