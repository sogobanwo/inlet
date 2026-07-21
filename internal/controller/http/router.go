// Package http is the controller layer (starter: gin router; here: stdlib
// ServeMux with Go 1.22 method+path patterns  see README deviations).
package http

import (
	"log/slog"
	"net/http"
)

// NewRouter assembles middleware and routes.
func NewRouter(l *slog.Logger, h *Handlers, admin *AdminHandlers, validateSession AdminSessionValidator, rateLimitPerMin int) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /v1/transfers", h.listTransfers)
	mux.HandleFunc("GET /v1/transfers/{id}", h.getTransfer)
	mux.HandleFunc("GET /v1/transfers/{id}/proof", h.getProof)
	mux.HandleFunc("POST /v1/wallets/{id}/deposit-routes", h.createDepositRoute)
	mux.HandleFunc("DELETE /v1/deposit-routes/{id}", h.deactivateDepositRoute)

	// Admin surface (FR-ADM-1): entirely separate auth from customer keys.
	mux.HandleFunc("POST /admin/login", admin.login)
	adminAuth := AdminSessionAuth(validateSession)
	mux.Handle("POST /admin/monitored-accounts", adminAuth(http.HandlerFunc(admin.createMonitoredAccount)))
	mux.Handle("DELETE /admin/monitored-accounts/{id}", adminAuth(http.HandlerFunc(admin.deactivateMonitoredAccount)))

	var handler http.Handler = mux
	handler = RateLimit(rateLimitPerMin)(handler)
	handler = Logging(l)(handler)
	handler = Recover(l)(handler)
	handler = RequestID(handler)
	return handler
}
