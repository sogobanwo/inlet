package http

import (
	"github.com/gin-gonic/gin"
)

// createDepositRoute: POST /v1/wallets/:id/deposit-routes  allocate a
// platform-assigned memo (IMPLEMENTATION.md §6) and return address + memo
// instructions. Memos are never user-supplied (FR-RTE-4).
func (h *Handlers) createDepositRoute(c *gin.Context) {
	notImplemented(c, "create deposit route")
}

func (h *Handlers) deactivateDepositRoute(c *gin.Context) {
	// Deactivate, never hard-delete: FR-RTE-6 (RESTRICT enforces it anyway).
	notImplemented(c, "deactivate deposit route")
}
