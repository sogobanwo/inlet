package http

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

const findDepositTimeout = 20 * time.Second

var stellarTxHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// DepositFinder looks a deposit up on-chain. *usecase.DepositFinder is the
// real one.
type DepositFinder interface {
	Find(ctx context.Context, userID, environment, txHash string) (*usecase.FoundDeposit, error)
}

type findDepositRequest struct {
	Chain  string `json:"chain"`
	TxHash string `json:"tx_hash"`
}

type findDepositResponse struct {
	// Status is "credited", or "unrouted" when the deposit was recorded but
	// staff must work out whose it is. Data is empty when unrouted.
	Status string                    `json:"status"`
	Data   []entity.CustomerTransfer `json:"data"`
}

// findDeposit: POST /v1/deposits/find
//
// @Summary      Find a missed deposit
// @Description  Looks a transaction up on-chain and records any deposit Inlet missed. Safe to repeat.
// @Tags         transfers
// @Accept       json
// @Produce      json
// @Param        request body findDepositRequest true "Transaction to look up"
// @Success      200 {object} findDepositResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      502 {object} errorResponse
// @Security     ApiKeyAuth
// @Router       /v1/deposits/find [post]
func (h *Handlers) findDeposit(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	var req findDepositRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.Chain != "stellar" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "chain must be stellar"})
		return
	}
	hash := strings.ToLower(strings.TrimSpace(req.TxHash))
	if !stellarTxHash.MatchString(hash) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "a transaction hash is 64 characters, using only 0-9 and a-f"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), findDepositTimeout)
	defer cancel()
	found, err := h.Finder.Find(ctx, identity.UserID, identity.Environment, hash)
	if errors.Is(err, usecase.ErrDepositNotFound) {
		respond(c, http.StatusNotFound, errorResponse{Error: "no deposit of yours was found in this transaction"})
		return
	}
	if err != nil {
		respond(c, http.StatusBadGateway, errorResponse{Error: "could not complete the lookup, please try again"})
		return
	}
	respond(c, http.StatusOK, findDepositResponse{Status: found.Status, Data: found.Transfers})
}
