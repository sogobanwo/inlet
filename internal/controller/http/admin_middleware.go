package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type adminCtxKey string

const adminIdentityKey adminCtxKey = "admin_identity"

type AdminIdentity struct {
	AdminUserID string
	Role        string
}

type AdminSessionValidator func(ctx context.Context, token string) (*AdminIdentity, error)

// AdminSessionAuthMiddleware is the admin-surface equivalent of APIKeyAuthMiddleware: bearer
// session token -> validated identity, attached to context for handlers
// (and their AdminMutationTx calls) to read.
func AdminSessionAuthMiddleware(validate AdminSessionValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
			c.Abort()
			return
		}

		raw := authHeader[7:] // Zero-allocation slice past "Bearer " prefix
		if raw == "" {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
			c.Abort()
			return
		}

		identity, err := validate(c.Request.Context(), raw)
		if err != nil {
			respond(c, http.StatusInternalServerError, errorResponse{Error: "session lookup failed"})
			c.Abort()
			return
		}
		if identity == nil {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "invalid or expired session"})
			c.Abort()
			return
		}

		// Store in Gin Context (sub-nanosecond lookup) and Request Context (for downstream DB/Tx helpers)
		c.Set(string(adminIdentityKey), identity)
		ctx := context.WithValue(c.Request.Context(), adminIdentityKey, identity)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func AdminIdentityFromContext(ctx context.Context) (*AdminIdentity, bool) {
	id, ok := ctx.Value(adminIdentityKey).(*AdminIdentity)
	return id, ok
}
