package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type CustomerIdentity struct {
	UserID      string
	Environment string
	// ReadOnly is set for people whose role only lets them look.
	ReadOnly bool
}

type customerCtxKey string

const customerIdentityKey customerCtxKey = "customer_identity"

// KeyLookup resolves a SHA-256 key hash to the owning customer, or nil if no
// active api_keys row matches (FR-TEN-2: only hashes are stored; the raw
// key is shown once). nil, nil means "not found"  mirrors
// AdminSessionValidator's convention, not an error.
type KeyLookup func(ctx context.Context, keyHash string) (*CustomerIdentity, error)

// APIKeyAuthMiddleware replaces the starter's JWT middleware: bearer token -> SHA-256
// -> api_keys.key_hash lookup (the UNIQUE index doubles as the auth index).
// Resolves to a CustomerIdentity attached to context, so handlers can scope
// queries by user_id (FR-TEN-1) rather than merely gate on "a key exists".
func APIKeyAuthMiddleware(lookup KeyLookup) gin.HandlerFunc {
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

		sum := sha256.Sum256([]byte(raw))
		identity, err := lookup(c.Request.Context(), hex.EncodeToString(sum[:]))
		if err != nil {
			respond(c, http.StatusInternalServerError, errorResponse{Error: "auth lookup failed"})
			c.Abort()
			return
		}
		if identity == nil {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "invalid api key"})
			c.Abort()
			return
		}

		if identity.ReadOnly && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			respond(c, http.StatusForbidden, errorResponse{Error: "Your role can look but not make changes. Ask an owner of your business."})
			c.Abort()
			return
		}

		// Store identity in both Gin Context (fast internal map) and Request Context for downstream DB queries
		c.Set(string(customerIdentityKey), identity)
		ctx := context.WithValue(c.Request.Context(), customerIdentityKey, identity)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func CustomerIdentityFromContext(ctx context.Context) (*CustomerIdentity, bool) {
	id, ok := ctx.Value(customerIdentityKey).(*CustomerIdentity)
	return id, ok
}
