package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/repo"
)

// Handlers carries the dependencies of the public API surface.
type Handlers struct {
	Store *repo.Postgres
}

// Static response payload to prevent repeated allocations during health checks
var healthOK = gin.H{"status": "ok"}

func (h *Handlers) healthz(c *gin.Context) {
	respond(c, http.StatusOK, healthOK)
}

// listTransfers: GET /v1/transfers  amount_raw must serialize as a STRING
// (uint256 exceeds JSON number safety; IMPLEMENTATION.md §9).
func (h *Handlers) listTransfers(c *gin.Context) {
	notImplemented(c, "list transfers")
}

func (h *Handlers) getTransfer(c *gin.Context) {
	notImplemented(c, "get transfer")
}

// getProof: GET /v1/transfers/:id/proof (P1  FR-MRK-2).
func (h *Handlers) getProof(c *gin.Context) {
	notImplemented(c, "merkle proof")
}
