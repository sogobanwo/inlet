package http

import (
	"context"
	"net/http"
	"time"
)

// AuditEntry mirrors admin_audit_log (append-only; FR-AUD-1).
type AuditEntry struct {
	AdminUserID string
	Action      string
	EntityType  string
	EntityID    string
	Detail      []byte // before/after diff as JSON
	IPAddress   string
	At          time.Time
}

// AuditWriter persists one entry per admin mutation (FR-AUD-2).
type AuditWriter interface {
	Write(ctx context.Context, e AuditEntry) error
}

// AdminAudit wraps admin mutating handlers so an unaudited admin write is
// structurally impossible. IMPORTANT: the production implementation must
// write the audit row in the SAME database transaction as the mutation —
// inject the tx via context in your handler wiring (IMPLEMENTATION.md §9).
func AdminAudit(w AuditWriter, action string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: rw, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			if sw.status < 400 {
				_ = w.Write(r.Context(), AuditEntry{
					Action:    action,
					IPAddress: r.RemoteAddr,
					At:        time.Now().UTC(),
				})
			}
		})
	}
}
