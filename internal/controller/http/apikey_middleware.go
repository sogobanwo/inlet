package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

// KeyLookup reports whether a SHA-256 key hash belongs to an active api_keys
// row (FR-TEN-2: only hashes are stored; the raw key is shown once).
type KeyLookup func(ctx context.Context, keyHash string) (ok bool, err error)

// APIKeyAuth replaces the starter's JWT middleware: bearer token -> SHA-256
// -> api_keys.key_hash lookup (the UNIQUE index doubles as the auth index).
func APIKeyAuth(lookup KeyLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if raw == "" || raw == r.Header.Get("Authorization") {
				respond(w, http.StatusUnauthorized, errorResponse{Error: "missing bearer token"})
				return
			}
			sum := sha256.Sum256([]byte(raw))
			ok, err := lookup(r.Context(), hex.EncodeToString(sum[:]))
			if err != nil {
				respond(w, http.StatusInternalServerError, errorResponse{Error: "auth lookup failed"})
				return
			}
			if !ok {
				respond(w, http.StatusUnauthorized, errorResponse{Error: "invalid api key"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
