package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

type (
	adminCtxKey string
)

// type AdminIdentity struct {
// 	AdminUserID string
// 	Role        string
// }

const adminIdentityKey adminCtxKey = "admin_identity"

// AdminSessionValidator now returns usecase.AdminIdentity directly — one
// identity type end to end (session validation -> context -> role checks),
// rather than a parallel HTTP-local struct that has to be converted at
// every boundary. The previous split caused AdminIdentityFromContext's
// type assertion to silently fail on every request once RequireAdminRole
// was added, since the stored and asserted types had drifted apart.
type AdminSessionValidator func(ctx context.Context, token string) (*usecase.AdminIdentity, error)

func AdminSessionAuthMiddleware(validate AdminSessionValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
			c.Abort()
			return
		}
		raw := authHeader[7:]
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
		c.Set(string(adminIdentityKey), identity)
		ctx := context.WithValue(c.Request.Context(), adminIdentityKey, identity)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func AdminIdentityFromContext(ctx context.Context) (*usecase.AdminIdentity, bool) {
	id, ok := ctx.Value(adminIdentityKey).(*usecase.AdminIdentity)
	return id, ok
}

// RequireAdminRole is a route-level guard, layered AFTER
// AdminSessionAuthMiddleware — authentication and authorization stay
// separate concerns.
func RequireAdminRole(roles ...usecase.AdminRole) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, ok := AdminIdentityFromContext(c.Request.Context())
		if !ok {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
			c.Abort()
			return
		}
		if err := usecase.RequireRole(identity, roles...); err != nil {
			respond(c, http.StatusForbidden, errorResponse{Error: "insufficient role for this action"})
			c.Abort()
			return
		}
		c.Next()
	}
}
