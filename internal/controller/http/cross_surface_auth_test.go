package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

// TestCrossSurfaceAuth_AdminSessionRejectedByAPIKeyAuth proves the two auth
// surfaces don't accidentally accept each other's tokens — a real admin
// session token presented as a customer Bearer key must be rejected, since
// APIKeyAuth's lookup is against api_keys, not admin_sessions.
func TestCrossSurfaceAuth_AdminSessionRejectedByAPIKeyAuth(t *testing.T) {
	router := gin.New()
	router.Use(APIKeyAuthMiddleware(func(context.Context, string) (*CustomerIdentity, error) {
		return nil, nil // simulates: this hash matches no api_keys row
	}))
	router.GET("/v1/wallets/:id", func(c *gin.Context) {
		t.Fatal("must not reach the handler with an admin token on a customer route")
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/wallets/abc", nil)
	req.Header.Set("Authorization", "Bearer some-admin-session-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCrossSurfaceAuth_APIKeyRejectedByAdminSessionAuth(t *testing.T) {
	router := gin.New()
	router.Use(AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) {
		return nil, nil // simulates: this hash matches no admin_sessions row
	}))
	router.POST("/admin/monitored-accounts", func(c *gin.Context) {
		t.Fatal("must not reach the handler with a customer API key on an admin route")
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer some-customer-api-key")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}
