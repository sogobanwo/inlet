package http

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type createWalletRequest struct {
	Label *string `json:"label,omitempty"`
}

type walletResponse struct {
	ID        string  `json:"id"`
	Label     *string `json:"label,omitempty"`
	CreatedAt string  `json:"created_at"`
}

// createWallet: POST /v1/wallets scoped to the authenticated customer.
//
// @Summary      Create a wallet
// @Description  Creates a wallet for the authenticated customer/tenant
// @Tags         wallets
// @Accept       json
// @Produce      json
// @Param        request body createWalletRequest true "Wallet payload"
// @Success      201 {object} walletResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/wallets [post]
func (h *Handlers) createWallet(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	var req createWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}

	wallet, err := h.Store.CreateWallet(c.Request.Context(), identity.UserID, identity.Environment, req.Label)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "create wallet failed"})
		return
	}

	respond(c, http.StatusCreated, walletResponse{
		ID:        wallet.ID,
		Label:     wallet.Label,
		CreatedAt: wallet.CreatedAt.Format(time.RFC3339),
	})
}

// getWallet: GET /v1/wallets/:id cross-tenant access returns 404, not
// 403 (no existence leak). The scoping query itself (WHERE id=$1 AND
// user_id=$2) makes "belongs to someone else" and "doesn't exist" produce
// the identical response.
//
// getWallet: GET /v1/wallets/:id ...
//
// @Summary      Get a wallet
// @Description  Fetches a wallet owned by the authenticated customer. Cross-tenant access returns 404.
// @Tags         wallets
// @Produce      json
// @Param        id path string true "Wallet ID"
// @Success      200 {object} walletResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/wallets/{id} [get]
func (h *Handlers) getWallet(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}

	id := c.Param("id")
	wallet, err := h.Store.GetWalletForUser(c.Request.Context(), id, identity.UserID, identity.Environment)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "lookup failed"})
		return
	}
	if wallet == nil {
		respond(c, http.StatusNotFound, errorResponse{Error: "wallet not found"})
		return
	}

	respond(c, http.StatusOK, walletResponse{
		ID:        wallet.ID,
		Label:     wallet.Label,
		CreatedAt: wallet.CreatedAt.Format(time.RFC3339),
	})
}
