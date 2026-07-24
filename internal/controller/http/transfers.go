package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
)

// Store is everything the public API handlers need from persistence.
// *repo.Postgres already satisfies this; the interface exists so handler
// tests can fake it without a real DB (mirrors AdminHandlers.Auth's
// adminAuther seam from ING-8).
type Store interface {
	CreateWallet(ctx context.Context, userID string, label *string) (entity.Wallet, error)
	GetWalletForUser(ctx context.Context, walletID, userID string) (*entity.Wallet, error)
	CreateDepositRoute(ctx context.Context, walletID, userID, chainName string) (entity.DepositRoute, error)
	DeactivateDepositRoute(ctx context.Context, routeID, userID string) error
}

// Handlers carries the dependencies of the public API surface.
type Handlers struct {
	Store Store
}

var healthOK = gin.H{"status": "ok"}

func (h *Handlers) healthz(c *gin.Context) {
	respond(c, http.StatusOK, healthOK)
}

func (h *Handlers) listTransfers(c *gin.Context) {
	notImplemented(c, "list transfers")
}

func (h *Handlers) getTransfer(c *gin.Context) {
	notImplemented(c, "get transfer")
}

func (h *Handlers) getProof(c *gin.Context) {
	notImplemented(c, "merkle proof")
}
