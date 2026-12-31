package http

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
)

// Store is everything the public API handlers need from persistence.
// *repo.Postgres already satisfies this; the interface exists so handler
// tests can fake it without a real DB (mirrors AdminHandlers.Auth's
// adminAuther seam from ING-8).
type Store interface {
	CreateWallet(ctx context.Context, userID, environment string, label *string) (entity.Wallet, error)
	GetWalletForUser(ctx context.Context, walletID, userID, environment string) (*entity.Wallet, error)
	CreateDepositRoute(ctx context.Context, walletID, userID, environment, chainName string) (entity.DepositRoute, error)
	GetDepositRoute(ctx context.Context, routeID, userID, environment string) (entity.DepositRoute, error)
	DeactivateDepositRoute(ctx context.Context, routeID, userID string) error
	ListTransfersForCustomer(ctx context.Context, filter entity.ListTransfersFilter) ([]entity.CustomerTransfer, error)
	GetTransferForCustomer(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error)
	GetTransferProof(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error)
	CustomerDailyVolume(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error)
	CreateWebhookEndpoint(ctx context.Context, userID, environment, url string) (entity.WebhookEndpoint, string, error)
	DeactivateWebhookEndpoint(ctx context.Context, endpointID, userID string) error
}

// Handlers carries the dependencies of the public API surface.
type Handlers struct {
	Store  Store
	Lists  ListStore
	Finder DepositFinder
	// Business may be nil in tests, which leaves /business out.
	Business Business
	Status   statusStore // may also be nil
}

var healthOK = gin.H{"status": "ok"}

// @Summary      Health check
// @Description  Public liveness endpoint, no auth required
// @Tags         health
// @Produce      json
// @Success      200 {object} map[string]string
// @Router       /healthz [get]
func (h *Handlers) healthz(c *gin.Context) {
	respond(c, http.StatusOK, healthOK)
}

// @Summary      Get transfer proof
// @Description  Returns the merkle proof for a confirmed transfer
// @Tags         transfers
// @Produce      json
// @Param        id path string true "Transfer ID"
// @Success      200 {object} entity.TransferProof
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/transfers/{id}/proof [get]
func (h *Handlers) getProof(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	transferID := c.Param("id")

	// First verify the transfer exists and belongs to the caller's tenant
	transfer, err := h.Store.GetTransferForCustomer(c.Request.Context(), transferID, identity.UserID, identity.Environment)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to retrieve transfer"})
		return
	}
	if transfer == nil {
		respond(c, http.StatusNotFound, errorResponse{Error: "transfer not found"})
		return
	}

	// Fetch proof
	proof, err := h.Store.GetTransferProof(c.Request.Context(), transferID, identity.UserID, identity.Environment)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to retrieve transfer proof"})
		return
	}
	if proof == nil {
		// Transfer exists for this tenant, but is not yet batched/closed
		respond(c, http.StatusConflict, errorResponse{Error: "transfer is not batched yet"})
		return
	}

	respond(c, http.StatusOK, proof)
}

// @Summary      Get daily volume analytics
// @Description  Returns trailing 24-hour confirmed deposit volume and transfer count grouped by chain and asset for the authenticated customer
// @Tags         analytics
// @Produce      json
// @Success      200 {object} map[string][]entity.CustomerVolume
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/analytics/volume [get]
func (h *Handlers) getVolumeAnalytics(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	volume, err := h.Store.CustomerDailyVolume(c.Request.Context(), identity.UserID, identity.Environment)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to retrieve volume analytics"})
		return
	}

	if volume == nil {
		volume = []entity.CustomerVolume{}
	}

	respond(c, http.StatusOK, gin.H{"items": volume})
}

// @Summary      List transfers
// @Description  Lists transfers for the authenticated customer, filterable and paginated
// @Tags         transfers
// @Produce      json
// @Param        wallet_id query string false "Filter by wallet ID"
// @Param        status    query string false "Filter by transfer status"
// @Param        memo      query string false "Filter by memo"
// @Param        limit     query int    false "Max results (default 20, max 100)"
// @Param        offset    query int    false "Pagination offset (default 0)"
// @Success      200 {object} map[string][]entity.CustomerTransfer
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/transfers [get]
func (h *Handlers) listTransfers(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	filter := entity.ListTransfersFilter{UserID: identity.UserID, Environment: identity.Environment, Limit: 20, Offset: 0}

	if wID := c.Query("wallet_id"); wID != "" {
		filter.WalletID = &wID
	}
	if status := c.Query("status"); status != "" {
		filter.Status = &status
	}
	if memo := c.Query("memo"); memo != "" {
		filter.Memo = &memo
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			if limit > 100 {
				limit = 100
			}
			filter.Limit = int32(limit)
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			filter.Offset = int32(offset)
		}
	}

	transfers, err := h.Store.ListTransfersForCustomer(c.Request.Context(), filter)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to list transfers"})
		return
	}

	if transfers == nil {
		transfers = []entity.CustomerTransfer{}
	}

	respond(c, http.StatusOK, gin.H{"data": transfers})
}

// @Summary      Get a transfer
// @Description  Fetches a single transfer owned by the authenticated customer
// @Tags         transfers
// @Produce      json
// @Param        id path string true "Transfer ID"
// @Success      200 {object} map[string]entity.CustomerTransfer
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/transfers/{id} [get]
func (h *Handlers) getTransfer(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	transferID := c.Param("id")
	if transferID == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "transfer id required"})
		return
	}

	transfer, err := h.Store.GetTransferForCustomer(c.Request.Context(), transferID, identity.UserID, identity.Environment)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "failed to get transfer"})
		return
	}
	if transfer == nil {
		respond(c, http.StatusNotFound, errorResponse{Error: "transfer not found"})
		return
	}

	respond(c, http.StatusOK, gin.H{"data": transfer})
}

func getUserIDFromContext(c *gin.Context) string {
	// 1. Check Gin Context Map
	if userID, exists := c.Get("user_id"); exists {
		if idStr, ok := userID.(string); ok && idStr != "" {
			return idStr
		}
	}

	// 2. Check Request Context (CustomerIdentity injected by auth middleware)
	if identity, ok := c.Request.Context().Value(customerIdentityKey).(*CustomerIdentity); ok && identity != nil {
		return identity.UserID
	}

	return ""
}
