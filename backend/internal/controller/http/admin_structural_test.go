package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

// trackingAdminMutationTx wraps fakeAdminMutationTx, additionally recording
// whether ANY mutation method was invoked used to prove, per real
// registered route, that the handler actually goes through
// usecase.AdminMutationTx rather than some other path.
type trackingAdminMutationTx struct {
	*fakeAdminMutationTx
	invoked bool
}

func (t *trackingAdminMutationTx) HaltChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID, reason string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.HaltChain(ctx, meta, chainID, reason)
}

func (t *trackingAdminMutationTx) ResumeChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.ResumeChain(ctx, meta, chainID)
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

func (t *trackingAdminMutationTx) OpenReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, transactionID string) (string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.OpenReconciliationCase(ctx, meta, transactionID)
}

func (t *trackingAdminMutationTx) AssignReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, assigneeAdminID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.AssignReconciliationCase(ctx, meta, caseID, assigneeAdminID)
}

func (t *trackingAdminMutationTx) ResolveReconciliationCaseByRouting(ctx context.Context, meta usecase.AdminMutationMeta, caseID, depositRouteID string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.ResolveReconciliationCaseByRouting(ctx, meta, caseID, depositRouteID)
}

func (t *trackingAdminMutationTx) WriteOffReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, note string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.WriteOffReconciliationCase(ctx, meta, caseID, note)
}

func (t *trackingAdminMutationTx) SetCustomerKYCStatus(ctx context.Context, meta usecase.AdminMutationMeta, customerID string, status usecase.KYCStatus, note string) error {
	t.invoked = true
	return t.fakeAdminMutationTx.SetCustomerKYCStatus(ctx, meta, customerID, status, note)
}

func (t *trackingAdminMutationTx) SetAssetApproval(ctx context.Context, meta usecase.AdminMutationMeta, assetID string, approved bool) error {
	t.invoked = true
	return t.fakeAdminMutationTx.SetAssetApproval(ctx, meta, assetID, approved)
}

func (t *trackingAdminMutationTx) CreateCustomer(ctx context.Context, meta usecase.AdminMutationMeta, email, orgName string) (string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.CreateCustomer(ctx, meta, email, orgName)
}

func (t *trackingAdminMutationTx) CreateOwnerLink(ctx context.Context, meta usecase.AdminMutationMeta, customerID, tokenHash string, expiresAt time.Time, mail func(email string) usecase.Email) (string, error) {
	t.invoked = true
	return t.fakeAdminMutationTx.CreateOwnerLink(ctx, meta, customerID, tokenHash, expiresAt, mail)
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
		if route.Path == "/admin/login" || route.Path == "/admin/login/code" || route.Path == "/admin/logout" {
			continue // only the caller's own session, not a mutation-through-Tx route by design
		}

		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			tx.invoked = false
			path := strings.NewReplacer(":id", "some-id").Replace(route.Path)

			// Consolidated payload that satisfies binding structs for all admin routes
			body := `{
				"chain_id":"x",
				"address":"y",
				"user_id":"z",
				"environment":"sandbox",
				"email":"a@b.com",
				"role":"ops",
				"display_name":"Test Admin",
				"transaction_id":"tx-1",
				"assignee_admin_id":"admin-2",
				"deposit_route_id":"route-1",
				"note":"resolved",
				"reason":"routine maintenance",
				"status":"verified"
			}`

			req := httptest.NewRequest(route.Method, path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer valid-token")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if !tx.invoked {
				t.Fatalf("STRUCTURAL VIOLATION: %s %s did not invoke any AdminMutationTx method (HTTP %d: %s) — "+
					"this route bypasses the audited mutation path entirely",
					route.Method, route.Path, rec.Code, rec.Body.String())
			}
		})
	}
}
