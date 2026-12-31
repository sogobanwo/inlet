package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/usecase"
)

// TestRoleGating_EveryAdminMutationRoute drives every non-GET /admin route on
// the REAL router with each staff role. Role rules live in route registration,
// so a handler-level test cannot catch a route registered with the wrong group.
//
// Expected matrix (superadmin > ops > support = read_only for mutations):
//   - staff management (/admin/staff...): superadmin only
//   - every other admin mutation (accounts, keys, reconciliation, chain
//     halt/resume): superadmin and ops
//   - support and read_only: 403 everywhere
//
// New admin mutation routes are picked up automatically via engine.Routes().
func TestRoleGating_EveryAdminMutationRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)

	identities := map[string]*usecase.AdminIdentity{
		"superadmin": {AdminUserID: "admin-1", Role: "superadmin"},
		"ops":        {AdminUserID: "admin-1", Role: "ops"},
		"support":    {AdminUserID: "admin-1", Role: "support"},
		"read_only":  {AdminUserID: "admin-1", Role: "read_only"},
	}
	current := identities["superadmin"]

	adminHandlers := &AdminHandlers{
		Auth: &fakeAdminAuther{token: "unused"},
		Tx:   &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{createID: "id-1"}},
	}
	validate := func(context.Context, string) (*usecase.AdminIdentity, error) { return current, nil }
	lookupAPIKey := func(context.Context, string) (*CustomerIdentity, error) { return nil, nil }

	router := NewRouter(testSlogLogger(), &Handlers{Store: &fakeStore{}}, adminHandlers, validate, lookupAPIKey, 10000, "sandbox")
	engine, ok := router.(*gin.Engine)
	if !ok {
		t.Fatalf("router is %T, expected *gin.Engine", router)
	}

	allowed := func(role, path string) bool {
		switch role {
		case "superadmin":
			return true
		case "ops":
			return !strings.HasPrefix(path, "/admin/staff")
		default:
			return false
		}
	}

	covered := map[string]bool{}
	for _, r := range engine.Routes() {
		if !strings.HasPrefix(r.Path, "/admin/") || r.Method == http.MethodGet || r.Path == "/admin/login" || r.Path == "/admin/login/code" || r.Path == "/admin/logout" {
			continue
		}
		covered[r.Method+" "+r.Path] = true

		for _, role := range []string{"superadmin", "ops", "support", "read_only"} {
			role, r := role, r
			t.Run(role+" "+r.Method+" "+r.Path, func(t *testing.T) {
				current = identities[role]
				path := strings.ReplaceAll(r.Path, ":id", "some-id")
				req := httptest.NewRequest(r.Method, path, bytes.NewBufferString(`{}`))
				req.Header.Set("Authorization", "Bearer test-token")
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()

				engine.ServeHTTP(rec, req)

				if allowed(role, r.Path) {
					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Fatalf("%s must be allowed on %s %s, got %d", role, r.Method, r.Path, rec.Code)
					}
				} else if rec.Code != http.StatusForbidden {
					t.Fatalf("%s must get 403 on %s %s, got %d", role, r.Method, r.Path, rec.Code)
				}
			})
		}
	}

	// Guard against the loop silently covering nothing.
	for _, want := range []string{"POST /admin/chains/:id/halt", "POST /admin/chains/:id/resume", "POST /admin/staff"} {
		if !covered[want] {
			t.Fatalf("route %q was not enumerated; covered: %v", want, covered)
		}
	}
}
