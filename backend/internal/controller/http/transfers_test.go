package http

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
)

func TestListTransfers_Success_Returns200AndData(t *testing.T) {
	now := time.Now().UTC()
	store := &fakeStore{
		listTransfersFn: func(ctx context.Context, filter entity.ListTransfersFilter) ([]entity.CustomerTransfer, error) {
			if filter.UserID != "user-1" {
				t.Fatalf("expected user-1, got %s", filter.UserID)
			}
			return []entity.CustomerTransfer{
				{
					ID:            "tx-1",
					Chain:         "ethereum",
					AssetSymbol:   "USDC",
					AssetDecimals: 6,
					AmountRaw:     "1000000000000000000000000", // uint256 test string
					Status:        "confirmed",
					CreatedAt:     now,
				},
			}, nil
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/transfers?limit=10&status=confirmed", nil,
		&CustomerIdentity{UserID: "user-1"}, nil)

	h.listTransfers(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetTransfer_NotFoundOrCrossTenant_Returns404(t *testing.T) {
	store := &fakeStore{
		getTransferFn: func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
			// Simulates either missing ID or tenant mismatch
			return nil, nil
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/transfers/tx-other-user", nil,
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "tx-other-user"}})

	h.getTransfer(c)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestListTransfers_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: nil}

	c, rec := newTestContext("GET", "/v1/transfers", nil, nil, nil)

	h.listTransfers(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestGetTransfer_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: nil}

	c, rec := newTestContext("GET", "/v1/transfers/tr_123", nil, nil, gin.Params{{Key: "id", Value: "tr_123"}})

	h.getTransfer(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestGetTransfer_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{
		getTransferFn: func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
			return nil, errors.New("database connection failed")
		},
	}
	h := &Handlers{Store: store}

	c, rec := newTestContext("GET", "/v1/transfers/tr_123", nil,
		&CustomerIdentity{UserID: "usr_123", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "tr_123"}})

	h.getTransfer(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 Internal Server Error, got %d", rec.Code)
	}
}

func TestGetProof_Success_Returns200AndProof(t *testing.T) {
	anchorChain := "stellar"
	anchorTx := "tx_stellar_123"
	store := &fakeStore{
		getTransferFn: func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
			return &entity.CustomerTransfer{ID: transferID, Status: "confirmed"}, nil
		},
		getTransferProofFn: func(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error) {
			return &entity.TransferProof{
				TransferID:   transferID,
				MerkleRoot:   "root_hex_123",
				ProofPath:    []entity.ProofPathEntry{{Hash: "sibling_hex", Position: "right"}},
				AnchorChain:  &anchorChain,
				AnchorTxHash: &anchorTx,
			}, nil
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/transfers/tr_123/proof", nil,
		&CustomerIdentity{UserID: "usr_123", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "tr_123"}})

	h.getProof(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetProof_TransferNotFoundOrCrossTenant_Returns404(t *testing.T) {
	store := &fakeStore{
		getTransferFn: func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
			return nil, nil // not found or belongs to another user
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/transfers/tr_other/proof", nil,
		&CustomerIdentity{UserID: "usr_123", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "tr_other"}})

	h.getProof(c)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", rec.Code)
	}
}

func TestGetProof_UnbatchedTransfer_Returns409(t *testing.T) {
	store := &fakeStore{
		getTransferFn: func(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
			return &entity.CustomerTransfer{ID: transferID, Status: "pending"}, nil
		},
		getTransferProofFn: func(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error) {
			return nil, nil // transfer exists but not batched yet
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/transfers/tr_pending/proof", nil,
		&CustomerIdentity{UserID: "usr_123", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "tr_pending"}})

	h.getProof(c)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetProof_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: nil}
	c, rec := newTestContext("GET", "/v1/transfers/tr_123/proof", nil, nil, gin.Params{{Key: "id", Value: "tr_123"}})

	h.getProof(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestGetVolumeAnalytics_Success_Returns200AndData(t *testing.T) {
	store := &fakeStore{
		customerDailyVolumeFn: func(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error) {
			if userID != "user-1" || environment != "sandbox" {
				t.Fatalf("unexpected user/env: %s / %s", userID, environment)
			}
			return []entity.CustomerVolume{
				{
					Chain:        "ethereum",
					Symbol:       "ETH",
					Decimals:     18,
					Transfers24h: 5,
					VolumeRaw24h: "5000000000000000000",
				},
				{
					Chain:        "stellar",
					Symbol:       "XLM",
					Decimals:     7,
					Transfers24h: 12,
					VolumeRaw24h: "120000000",
				},
			}, nil
		},
	}

	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/analytics/volume", nil,
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, nil)

	h.getVolumeAnalytics(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetVolumeAnalytics_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: nil}
	c, rec := newTestContext("GET", "/v1/analytics/volume", nil, nil, nil)

	h.getVolumeAnalytics(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestGetVolumeAnalytics_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{
		customerDailyVolumeFn: func(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error) {
			return nil, errors.New("db error")
		},
	}
	h := &Handlers{Store: store}
	c, rec := newTestContext("GET", "/v1/analytics/volume", nil,
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, nil)

	h.getVolumeAnalytics(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 Internal Server Error, got %d", rec.Code)
	}
}
