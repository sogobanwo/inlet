package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

// trackingAdminMutationTx wraps fakeAdminMutationTx, additionally recording
// whether ANY mutation method was invoked — used to prove, per real
// registered route, that the handler actually goes through
// usecase.AdminMutationTx rather than some other path.
type trackingAdminMutationTx struct {
	*fakeAdminMutationTx
	invoked bool
}

func (t *trackingAdminMutationTx) CreateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, chainID, address string) (string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.CreateMonitoredAccount(ctx, meta, chainID, address)
}

func (t *trackingAdminMutationTx) DeactivateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, accountID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.DeactivateMonitoredAccount(ctx, meta, accountID)
}

func (t *trackingAdminMutationTx) CreateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, userID, environment string) (string, string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.CreateAPIKey(ctx, meta, userID, environment)
}

func (t *trackingAdminMutationTx) DeactivateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, keyID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.DeactivateAPIKey(ctx, meta, keyID)
}

func (t *trackingAdminMutationTx) CreateStaff(ctx context.Context, meta usecase.AdminMutationMeta, email, displayName string, role usecase.AdminRole) (string, string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.CreateStaff(ctx, meta, email, displayName, role)
}

func (t *trackingAdminMutationTx) DeactivateStaff(ctx context.Context, meta usecase.AdminMutationMeta, staffID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.DeactivateStaff(ctx, meta, staffID)
}

type trackingAdminMutationTxBeginner struct {
	tx *trackingAdminMutationTx
}

func (f *trackingAdminMutationTxBeginner) BeginAdminMutationTx(context.Context) (usecase.AdminMutationTx, error) {
	return f.tx, nil
}

func testSlogLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// TestStructural_EveryAdminMutationRouteGoesThroughAuditedTx enumerates
// gin's REAL, LIVE route table (router.Routes() — never hand-maintained,
// so it can't drift out of sync with what's actually registered) and,
// for every mutating /admin/* route except the unauthenticated login
// endpoint, fires a real request through the real router and asserts the
// tracking fake recorded a call. Combined with the per-method audit tests
// elsewhere (proving every AdminMutationTx method itself always writes an
// audit row), this closes the full route -> transactional-interface ->
// audit chain with no new production bookkeeping to maintain — the
// guarantee comes from AdminMutationTx's closed method set (a handler
// literally cannot reach an unaudited mutation, since nothing else is
// exposed) plus this test catching the day someone tries to route around
// it entirely.
func TestStructural_EveryAdminMutationRouteGoesThroughAuditedTx(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tx := &trackingAdminMutationTx{fakeAdminMutationTx: &fakeAdminMutationTx{
		createID: "id-1",
	}}
	adminHandlers := &AdminHandlers{
		Auth: &fakeAdminAuther{token: "unused"},
		Tx:   &trackingAdminMutationTxBeginner{tx: tx},
	}
	handlers := &Handlers{Store: &fakeStore{}}
	validate := func(context.Context, string) (*usecase.AdminIdentity, error) {
		return &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "superadmin"}, nil
	}
	lookupAPIKey := func(context.Context, string) (*CustomerIdentity, error) { return nil, nil }

	router := NewRouter(testSlogLogger(), handlers, adminHandlers, validate, lookupAPIKey, 10000, "sandbox")

	engine, ok := router.(*gin.Engine)
	if !ok {
		t.Fatalf("expected router to be *gin.Engine, got %T", router)
	}

	for _, route := range engine.Routes() {
		t.Logf("discovered route: %s %s", route.Method, route.Path)
		if !strings.HasPrefix(route.Path, "/admin/") {
			continue
		}
		if route.Method != http.MethodPost && route.Method != http.MethodDelete {
			continue
		}
		if route.Path == "/admin/login" {
			continue // unauthenticated, not a mutation-through-Tx route by design
		}

		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			tx.invoked = false
			path := strings.NewReplacer(":id", "some-id").Replace(route.Path)

			req := httptest.NewRequest(route.Method, path, strings.NewReader(`{"chain_id":"x","address":"y","user_id":"z","environment":"sandbox","email":"a@b.com","role":"ops"}`))
			req.Header.Set("Authorization", "Bearer valid-token")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if !tx.invoked {
				t.Fatalf("STRUCTURAL VIOLATION: %s %s did not invoke any AdminMutationTx method — "+
					"this route bypasses the audited mutation path entirely", route.Method, route.Path)
			}
		})
	}
}
