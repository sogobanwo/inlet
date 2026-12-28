package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

type finderFunc func(userID, environment, hash string) (*usecase.FoundDeposit, error)

func (f finderFunc) Find(_ context.Context, userID, environment, hash string) (*usecase.FoundDeposit, error) {
	return f(userID, environment, hash)
}

func TestFindDeposit(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	unrouted := &usecase.FoundDeposit{Status: usecase.DepositUnrouted, Transfers: []entity.CustomerTransfer{}}
	for name, tc := range map[string]struct {
		body  map[string]string
		found *usecase.FoundDeposit
		err   error
		want  int
	}{
		"found":          {map[string]string{"chain": "stellar", "tx_hash": " " + strings.ToUpper(hash)}, unrouted, nil, http.StatusOK},
		"not found":      {map[string]string{"chain": "stellar", "tx_hash": hash}, nil, usecase.ErrDepositNotFound, http.StatusNotFound},
		"lookup failed":  {map[string]string{"chain": "stellar", "tx_hash": hash}, nil, errors.New("horizon down"), http.StatusBadGateway},
		"bad hash":       {map[string]string{"chain": "stellar", "tx_hash": "../ledgers"}, nil, nil, http.StatusBadRequest},
		"another chain":  {map[string]string{"chain": "ethereum", "tx_hash": hash}, nil, nil, http.StatusBadRequest},
		"nothing at all": {map[string]string{}, nil, nil, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			h := &Handlers{Finder: finderFunc(func(userID, environment, got string) (*usecase.FoundDeposit, error) {
				if tc.want == http.StatusBadRequest {
					t.Fatal("an invalid request must not reach the chain")
				}
				if userID != "user-1" || environment != "sandbox" || got != hash {
					t.Fatalf("unexpected lookup: %s %s %s", userID, environment, got)
				}
				return tc.found, tc.err
			})}
			c, rec := newTestContext("POST", "/v1/deposits/find", tc.body, &CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, nil)
			h.findDeposit(c)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusOK && rec.Body.String() != `{"status":"unrouted","data":[]}` {
				t.Fatalf("unexpected body %s", rec.Body.String())
			}
		})
	}

	c, rec := newTestContext("POST", "/v1/deposits/find", nil, nil, nil)
	(&Handlers{}).findDeposit(c)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}
