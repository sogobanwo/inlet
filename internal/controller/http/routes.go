package http

import "net/http"

// createDepositRoute: POST /v1/wallets/{id}/deposit-routes — allocate a
// platform-assigned memo (IMPLEMENTATION.md §6) and return address + memo
// instructions. Memos are never user-supplied (FR-RTE-4).
func (h *Handlers) createDepositRoute(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w, "create deposit route")
}

func (h *Handlers) deactivateDepositRoute(w http.ResponseWriter, _ *http.Request) {
	// Deactivate, never hard-delete: FR-RTE-6 (RESTRICT enforces it anyway).
	notImplemented(w, "deactivate deposit route")
}
