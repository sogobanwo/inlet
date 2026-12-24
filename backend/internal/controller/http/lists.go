package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
)

// ListStore backs the endpoints that list everything a customer owns.
type ListStore interface {
	ListWallets(ctx context.Context, userID, environment string) ([]entity.CustomerWallet, error)
	ListWebhookEndpoints(ctx context.Context, userID, environment string) ([]entity.CustomerWebhookEndpoint, error)
	ListWebhookEvents(ctx context.Context, userID, environment string) ([]entity.CustomerWebhookEvent, error)
	ListProofBatches(ctx context.Context, userID, environment string) ([]entity.CustomerProofBatch, error)
}

func respondList[T any](c *gin.Context, list func(ctx context.Context, userID, environment string) ([]T, error)) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	items, err := list(c.Request.Context(), identity.UserID, identity.Environment)
	if err != nil {
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to load the list"})
		return
	}
	respond(c, http.StatusOK, gin.H{"data": items})
}

// listWallets: GET /v1/wallets
//
// @Summary      List wallets
// @Description  Every wallet with its deposit routes
// @Tags         wallets
// @Produce      json
// @Success      200 {object} map[string][]entity.CustomerWallet
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/wallets [get]
func (h *Handlers) listWallets(c *gin.Context) { respondList(c, h.Lists.ListWallets) }

// listWebhookEndpoints: GET /v1/webhook-endpoints
//
// @Summary      List webhook endpoints
// @Tags         webhook-endpoints
// @Produce      json
// @Success      200 {object} map[string][]entity.CustomerWebhookEndpoint
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/webhook-endpoints [get]
func (h *Handlers) listWebhookEndpoints(c *gin.Context) {
	respondList(c, h.Lists.ListWebhookEndpoints)
}

// listWebhookEvents: GET /v1/webhook-events
//
// @Summary      List recent webhook events
// @Description  The 50 newest events with their delivery status
// @Tags         webhook-endpoints
// @Produce      json
// @Success      200 {object} map[string][]entity.CustomerWebhookEvent
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/webhook-events [get]
func (h *Handlers) listWebhookEvents(c *gin.Context) { respondList(c, h.Lists.ListWebhookEvents) }

// listProofBatches: GET /v1/proof-batches
//
// @Summary      List proof batches
// @Description  The 50 newest batches holding at least one of the caller's transfers
// @Tags         transfers
// @Produce      json
// @Success      200 {object} map[string][]entity.CustomerProofBatch
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/proof-batches [get]
func (h *Handlers) listProofBatches(c *gin.Context) { respondList(c, h.Lists.ListProofBatches) }
