package http

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/repo"
)

type createDepositRouteRequest struct {
	Chain string `json:"chain"`
}

type depositRouteResponse struct {
	ID       string  `json:"id"`
	Address  string  `json:"address"`
	MemoType *string `json:"memo_type,omitempty"`
	Memo     *string `json:"memo,omitempty"`
}

// createDepositRoute: POST /v1/wallets/:id/deposit-routes  allocates a
// platform-assigned memo (or the whole account on chains without memos) inside
// the route-creation transaction (IMPLEMENTATION.md §6). Memos are NEVER
// user-supplied (FR-RTE-4) the request only names the chain.
//
// createDepositRoute: POST /v1/wallets/:id/deposit-routes ...
//
// @Summary      Create a deposit route
// @Description  Allocates a platform-assigned deposit address (and memo, if required) for a wallet on the given chain
// @Tags         deposit-routes
// @Accept       json
// @Produce      json
// @Param        id      path string                    true "Wallet ID"
// @Param        request body createDepositRouteRequest true "Chain to allocate a route on"
// @Success      201 {object} depositRouteResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      503 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/wallets/{id}/deposit-routes [post]
func (h *Handlers) createDepositRoute(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	walletID := c.Param("id")

	var req createDepositRouteRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.Chain == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "chain is required"})
		return
	}

	route, err := h.Store.CreateDepositRoute(c.Request.Context(), walletID, identity.UserID, identity.Environment, req.Chain)
	if err != nil {
		switch {
		case errors.Is(err, repo.ErrWalletNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "wallet not found"})
		case errors.Is(err, repo.ErrChainNotFound):
			respond(c, http.StatusBadRequest, errorResponse{Error: "unknown chain"})
		case errors.Is(err, repo.ErrMemoNotSupported):
			respond(c, http.StatusBadRequest, errorResponse{Error: "chain does not support memos"})
		case errors.Is(err, repo.ErrNoActiveAccount):
			respond(c, http.StatusInternalServerError, errorResponse{Error: "no active account available for this chain"})
		case errors.Is(err, repo.ErrMemoAllocationFailed):
			respond(c, http.StatusServiceUnavailable, errorResponse{Error: "could not allocate a deposit route, please retry"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "create deposit route failed"})
		}
		return
	}

	respond(c, http.StatusCreated, depositRouteResponse{
		ID: route.ID, Address: route.Address, MemoType: route.MemoType, Memo: route.Memo,
	})
}

type depositRouteDetailResponse struct {
	ID                 string  `json:"id"`
	MonitoredAccountID string  `json:"monitored_account_id"`
	ChainID            string  `json:"chain_id"`
	WalletID           string  `json:"wallet_id"`
	Address            string  `json:"address"`
	MemoType           *string `json:"memo_type,omitempty"`
	Memo               *string `json:"memo,omitempty"`
	Active             bool    `json:"active"`
}

// @Summary      Get a deposit route
// @Description  Fetches a deposit route owned by the authenticated customer
// @Tags         deposit-routes
// @Produce      json
// @Param        id path string true "Deposit Route ID"
// @Success      200 {object} depositRouteDetailResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/deposit-routes/{id} [get]
func (h *Handlers) getDepositRoute(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	r, err := h.Store.GetDepositRoute(c.Request.Context(), c.Param("id"), identity.UserID, identity.Environment)
	if errors.Is(err, repo.ErrRouteNotFound) {
		respond(c, http.StatusNotFound, errorResponse{Error: "deposit route not found"})
		return
	}
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "get deposit route failed"})
		return
	}
	respond(c, http.StatusOK, depositRouteDetailResponse{
		ID: r.ID, MonitoredAccountID: r.MonitoredAccountID, ChainID: r.ChainID, WalletID: r.WalletID,
		Address: r.Address, MemoType: r.MemoType, Memo: r.Memo, Active: r.Active,
	})
}

// deactivateDepositRoute: DELETE /v1/deposit-routes/:id deactivate,
// never hard-delete (FR-RTE-6; RESTRICT backstops this at the DB layer
// too, T15). Scoped by ownership in the update itself cross-tenant is a
// clean 404, mirroring wallets.
//
// deactivateDepositRoute: DELETE /v1/deposit-routes/:id ...
//
// @Summary      Deactivate a deposit route
// @Description  Deactivates (never hard-deletes) a deposit route owned by the authenticated customer
// @Tags         deposit-routes
// @Param        id path string true "Deposit Route ID"
// @Success      204 "No Content"
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/deposit-routes/{id} [delete]
func (h *Handlers) deactivateDepositRoute(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	id := c.Param("id")

	if err := h.Store.DeactivateDepositRoute(c.Request.Context(), id, identity.UserID); err != nil {
		if errors.Is(err, repo.ErrRouteNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "deposit route not found"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}
