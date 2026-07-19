package http

import (
	"net/http"

	"github.com/jes-labs/inlet/internal/repo"
)

// Handlers carries the dependencies of the public API surface.
type Handlers struct {
	Store *repo.Postgres
}

func (h *Handlers) healthz(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

// listTransfers: GET /v1/transfers — amount_raw must serialize as a STRING
// (uint256 exceeds JSON number safety; IMPLEMENTATION.md §9).
func (h *Handlers) listTransfers(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w, "list transfers")
}

func (h *Handlers) getTransfer(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w, "get transfer")
}

// getProof: GET /v1/transfers/{id}/proof (P1 — FR-MRK-2).
func (h *Handlers) getProof(w http.ResponseWriter, _ *http.Request) {
	notImplemented(w, "merkle proof")
}
