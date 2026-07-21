package http

import (
	"context"
	"net/http"
	"strings"
)

type adminCtxKey string

const adminIdentityKey adminCtxKey = "admin_identity"

type AdminIdentity struct {
	AdminUserID string
	Role        string
}

type AdminSessionValidator func(ctx context.Context, token string) (*AdminIdentity, error)

// AdminSessionAuth is the admin-surface equivalent of APIKeyAuth: bearer
// session token -> validated identity, attached to context for handlers
// (and their AdminMutationTx calls) to read.
func AdminSessionAuth(validate AdminSessionValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if raw == "" || raw == r.Header.Get("Authorization") {
				respond(w, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
				return
			}
			identity, err := validate(r.Context(), raw)
			if err != nil {
				respond(w, http.StatusInternalServerError, errorResponse{Error: "session lookup failed"})
				return
			}
			if identity == nil {
				respond(w, http.StatusUnauthorized, errorResponse{Error: "invalid or expired session"})
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminIdentityKey, identity)))
		})
	}
}

func AdminIdentityFromContext(ctx context.Context) (*AdminIdentity, bool) {
	id, ok := ctx.Value(adminIdentityKey).(*AdminIdentity)
	return id, ok
}
