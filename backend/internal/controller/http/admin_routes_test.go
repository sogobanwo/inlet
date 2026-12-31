package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

func init() {
	// Disable debug logging in tests to keep test runs fast and logs clean
	gin.SetMode(gin.TestMode)
}

// --- fakes ---

type fakeAdminMutationTx struct {
	createID      string
	createErr     error
	deactivateErr error
	committed     bool
	rolledBack    bool
	commitErr     error

	// API key mocks
	rawAPIKey   string
	apiKeyID    string
	apiKeyErr   error
	deactKeyErr error

	createAPIKeyFn     func(ctx context.Context, meta usecase.AdminMutationMeta, userID, environment string) (string, string, error)
	deactivateAPIKeyFn func(ctx context.Context, meta usecase.AdminMutationMeta, keyID string) error
	createStaffFn      func(ctx context.Context, meta usecase.AdminMutationMeta, email, displayName string, role usecase.AdminRole) (string, string, error)
	deactivateStaffFn  func(ctx context.Context, meta usecase.AdminMutationMeta, staffID string) error

	openReconciliationCaseFn     func(ctx context.Context, meta usecase.AdminMutationMeta, transactionID string) (string, error)
	assignReconciliationCaseFn   func(ctx context.Context, meta usecase.AdminMutationMeta, caseID, assigneeAdminID string) error
	resolveReconciliationCaseFn  func(ctx context.Context, meta usecase.AdminMutationMeta, caseID, depositRouteID string) error
	writeOffReconciliationCaseFn func(ctx context.Context, meta usecase.AdminMutationMeta, caseID, note string) error

	haltChainFn   func(ctx context.Context, meta usecase.AdminMutationMeta, chainID, reason string) error
	resumeChainFn func(ctx context.Context, meta usecase.AdminMutationMeta, chainID string) error

	setCustomerKYCStatusFn func(ctx context.Context, meta usecase.AdminMutationMeta, customerID string, status usecase.KYCStatus, note string) error
}

func (f *fakeAdminMutationTx) CreateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, chainID, address string) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	if f.createID != "" {
		return f.createID, nil
	}
	return "acct-1", nil
}

func (f *fakeAdminMutationTx) DeactivateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, accountID string) error {
	return f.deactivateErr
}

func (f *fakeAdminMutationTx) CreateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, userID, environment string) (string, string, error) {
	if f.createAPIKeyFn != nil {
		return f.createAPIKeyFn(ctx, meta, userID, environment)
	}
	return "", "", nil
}

func (f *fakeAdminMutationTx) DeactivateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, keyID string) error {
	if f.deactivateAPIKeyFn != nil {
		return f.deactivateAPIKeyFn(ctx, meta, keyID)
	}
	return nil
}

func (f *fakeAdminMutationTx) Commit() error {
	f.committed = true
	return f.commitErr
}

func (f *fakeAdminMutationTx) Rollback() error {
	f.rolledBack = true
	return nil
}

type fakeAdminMutationTxBeginner struct {
	tx       *fakeAdminMutationTx
	beginErr error
}

func (f *fakeAdminMutationTxBeginner) BeginAdminMutationTx(_ context.Context) (usecase.AdminMutationTx, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}

func (f *fakeAdminMutationTx) SetCustomerKYCStatus(ctx context.Context, meta usecase.AdminMutationMeta, customerID string, status usecase.KYCStatus, note string) error {
	if f.setCustomerKYCStatusFn != nil {
		return f.setCustomerKYCStatusFn(ctx, meta, customerID, status, note)
	}
	return nil
}

func (f *fakeAdminMutationTx) CreateStaff(ctx context.Context, meta usecase.AdminMutationMeta, email, displayName string, role usecase.AdminRole) (string, string, error) {
	if f.createStaffFn != nil {
		return f.createStaffFn(ctx, meta, email, displayName, role)
	}
	return "staff-1", "generated-password", nil
}

func (f *fakeAdminMutationTx) DeactivateStaff(ctx context.Context, meta usecase.AdminMutationMeta, staffID string) error {
	if f.deactivateStaffFn != nil {
		return f.deactivateStaffFn(ctx, meta, staffID)
	}
	return nil
}

func (f *fakeAdminMutationTx) OpenReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, transactionID string) (string, error) {
	if f.openReconciliationCaseFn != nil {
		return f.openReconciliationCaseFn(ctx, meta, transactionID)
	}
	return "", nil
}

func (f *fakeAdminMutationTx) AssignReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, assigneeAdminID string) error {
	if f.assignReconciliationCaseFn != nil {
		return f.assignReconciliationCaseFn(ctx, meta, caseID, assigneeAdminID)
	}
	return nil
}

func (f *fakeAdminMutationTx) ResolveReconciliationCaseByRouting(ctx context.Context, meta usecase.AdminMutationMeta, caseID, depositRouteID string) error {
	if f.resolveReconciliationCaseFn != nil {
		return f.resolveReconciliationCaseFn(ctx, meta, caseID, depositRouteID)
	}
	return nil
}

func (f *fakeAdminMutationTx) WriteOffReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, note string) error {
	if f.writeOffReconciliationCaseFn != nil {
		return f.writeOffReconciliationCaseFn(ctx, meta, caseID, note)
	}
	return nil
}

func (f *fakeAdminMutationTx) HaltChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID, reason string) error {
	if f.haltChainFn != nil {
		return f.haltChainFn(ctx, meta, chainID, reason)
	}
	return nil
}

func (f *fakeAdminMutationTx) CreateOwnerLink(context.Context, usecase.AdminMutationMeta, string, string, time.Time, func(string) usecase.Email) (string, error) {
	return "owner@example.com", nil
}

func (f *fakeAdminMutationTx) CreateCustomer(context.Context, usecase.AdminMutationMeta, string, string) (string, error) {
	return f.createID, nil
}

func (f *fakeAdminMutationTx) SetAssetApproval(_ context.Context, _ usecase.AdminMutationMeta, assetID string, _ bool) error {
	if assetID == "missing" {
		return usecase.ErrNotFound
	}
	return nil
}

func (f *fakeAdminMutationTx) ResumeChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID string) error {
	if f.resumeChainFn != nil {
		return f.resumeChainFn(ctx, meta, chainID)
	}
	return nil
}

// helper to create a Gin context wired with a ResponseRecorder and Request
func newGinTestContext(method, target string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, target, bytes.NewReader(body))
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	return c, rec
}

// withAdminIdentity injects a resolved identity directly into the request context
func withAdminIdentity(c *gin.Context, id *usecase.AdminIdentity) {
	c.Set(string(adminIdentityKey), id)
	ctx := context.WithValue(c.Request.Context(), adminIdentityKey, id)
	c.Request = c.Request.WithContext(ctx)
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorResponse {
	t.Helper()
	var er errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&er); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return er
}

// --- createMonitoredAccount ---

func TestCreateMonitoredAccount_Success_Returns201(t *testing.T) {
	tx := &fakeAdminMutationTx{createID: "acct-1"}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "ops"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp monitoredAccountResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID != "acct-1" {
		t.Fatalf("expected id acct-1, got %s", resp.ID)
	}
	if !tx.committed {
		t.Fatal("expected the transaction to be committed on success")
	}
}

func TestCreateMonitoredAccount_MissingIdentity_Returns401(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_MissingFields_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "", Address: ""})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_InvalidJSON_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", []byte("not json"))
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_DuplicateAddress_Returns409(t *testing.T) {
	tx := &fakeAdminMutationTx{createErr: usecase.ErrDuplicateAddress}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	er := decodeError(t, rec)
	if er.Error == "" {
		t.Fatal("expected a clean, non-empty error message")
	}
	if tx.committed {
		t.Fatal("must not commit on a duplicate-address error")
	}
	if !tx.rolledBack {
		t.Fatal("expected rollback on a duplicate-address error")
	}
}

func TestCreateMonitoredAccount_GenericMutationError_Returns500NotLeaked(t *testing.T) {
	tx := &fakeAdminMutationTx{createErr: errUnexpectedForTest}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	er := decodeError(t, rec)
	if bytes.Contains([]byte(er.Error), []byte(errUnexpectedForTest.Error())) {
		t.Fatal("raw internal error text should not leak into the HTTP response")
	}
}

func TestCreateMonitoredAccount_BeginTxError_Returns500(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{beginErr: errUnexpectedForTest}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/monitored-accounts", body)
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.createMonitoredAccount(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// --- deactivateMonitoredAccount ---

func TestDeactivateMonitoredAccount_Success_Returns204(t *testing.T) {
	tx := &fakeAdminMutationTx{}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	router := gin.New()

	// Inject admin identity middleware for testing
	router.DELETE("/admin/monitored-accounts/:id", func(c *gin.Context) {
		withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})
		c.Next()
	}, h.deactivateMonitoredAccount)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/admin/monitored-accounts/acct-1", nil)

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if !tx.committed {
		t.Fatal("expected commit on success")
	}
}

func TestDeactivateMonitoredAccount_NotFound_Returns404(t *testing.T) {
	tx := &fakeAdminMutationTx{deactivateErr: usecase.ErrNotFound}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	c, rec := newGinTestContext(http.MethodDelete, "/admin/monitored-accounts/nope", nil)
	c.Params = gin.Params{gin.Param{Key: "id", Value: "nope"}}
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.deactivateMonitoredAccount(c)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDeactivateMonitoredAccount_MissingID_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	c, rec := newGinTestContext(http.MethodDelete, "/admin/monitored-accounts/", nil)
	c.Params = gin.Params{gin.Param{Key: "id", Value: ""}}
	withAdminIdentity(c, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	h.deactivateMonitoredAccount(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestDeactivateMonitoredAccount_MissingIdentity_Returns401(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	c, rec := newGinTestContext(http.MethodDelete, "/admin/monitored-accounts/acct-1", nil)
	c.Params = gin.Params{gin.Param{Key: "id", Value: "acct-1"}}

	h.deactivateMonitoredAccount(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

// --- AdminSessionAuth middleware ---
func TestAdminSessionAuth_MissingHeader_Returns401(t *testing.T) {
	called := false
	mw := AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) { return nil, nil })
	router := gin.New()
	router.Use(mw)
	router.POST("/admin/monitored-accounts", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if called {
		t.Fatal("next handler must not run without a bearer token")
	}
}

func TestAdminSessionAuth_InvalidToken_Returns401(t *testing.T) {
	mw := AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) { return nil, nil })
	router := gin.New()
	router.Use(mw)
	router.POST("/admin/monitored-accounts", func(c *gin.Context) {
		t.Fatal("next handler must not run for an invalid session")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer bogus-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAdminSessionAuth_ValidToken_AttachesIdentityAndCallsNext(t *testing.T) {
	want := &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "ops"}
	var gotIdentity *usecase.AdminIdentity
	mw := AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) { return want, nil })
	router := gin.New()
	router.Use(mw)
	router.POST("/admin/monitored-accounts", func(c *gin.Context) {
		id, ok := AdminIdentityFromContext(c.Request.Context())
		if !ok {
			t.Fatal("expected identity in context")
		}
		gotIdentity = id
		c.Status(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if gotIdentity != want {
		t.Fatal("expected the resolved identity to be passed through to the handler")
	}
}

func TestAdminSessionAuth_ValidatorError_Returns500(t *testing.T) {
	mw := AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) { return nil, errUnexpectedForTest })
	router := gin.New()
	router.Use(mw)
	router.POST("/admin/monitored-accounts", func(c *gin.Context) {
		t.Fatal("next handler must not run when validation itself errors")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// --- login ---

type fakeAdminAuther struct {
	token    string
	loginErr error
}

func (f *fakeAdminAuther) Login(_ context.Context, _, _ string) (string, error) {
	if f.loginErr != nil {
		return "", f.loginErr
	}
	return f.token, nil
}

func (f *fakeAdminAuther) ConfirmLogin(_ context.Context, _, _ string) (string, error) {
	return "session", f.loginErr
}

func TestLoginCode(t *testing.T) {
	for err, want := range map[error]int{nil: 200, usecase.ErrWrongCode: 400, usecase.ErrCodeEnded: 410, errUnexpectedForTest: 500} {
		h := &AdminHandlers{Auth: &fakeAdminAuther{loginErr: err}}
		c, rec := newGinTestContext(http.MethodPost, "/admin/login/code", []byte(`{"token":"t","code":"123456"}`))
		h.loginCode(c)
		if rec.Code != want {
			t.Errorf("%v: got %d, want %d", err, rec.Code, want)
		}
	}
}

func TestLogin_Success_AsksForTheCode(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{token: "code-token-abc"}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "correct"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/login", body)

	h.login(c)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp loginCodeResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.CodeToken != "code-token-abc" {
		t.Fatalf("expected token code-token-abc, got %s", resp.CodeToken)
	}
}

func TestLogin_InvalidCredentials_Returns401(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{loginErr: usecase.ErrInvalidCredentials}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "wrong"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/login", body)

	h.login(c)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestLogin_InvalidJSON_Returns400(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{}}

	c, rec := newGinTestContext(http.MethodPost, "/admin/login", []byte("not json"))

	h.login(c)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestLogin_UnexpectedError_Returns500(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{loginErr: errUnexpectedForTest}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "x"})
	c, rec := newGinTestContext(http.MethodPost, "/admin/login", body)

	h.login(c)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

var errUnexpectedForTest = errUnexpected{}

type errUnexpected struct{}

func (errUnexpected) Error() string { return "unexpected internal failure" }

func TestRequireAdminRole_AllowedRole_CallsNext(t *testing.T) {
	called := false
	router := gin.New()
	router.Use(AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) {
		return &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "ops"}, nil
	}))
	router.POST("/admin/monitored-accounts", RequireAdminRole(usecase.RoleSuperadmin, usecase.RoleOps), func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !called {
		t.Fatalf("expected 200 and next called, got %d called=%v", rec.Code, called)
	}
}

func TestRequireAdminRole_DisallowedRole_Returns403(t *testing.T) {
	router := gin.New()
	router.Use(AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) {
		return &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "support"}, nil
	}))
	router.POST("/admin/staff", RequireAdminRole(usecase.RoleSuperadmin), func(c *gin.Context) {
		t.Fatal("next handler must not run for a disallowed role")
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/staff", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestRequireAdminRole_ReadOnly_CannotMutate(t *testing.T) {
	router := gin.New()
	router.Use(AdminSessionAuthMiddleware(func(context.Context, string) (*usecase.AdminIdentity, error) {
		return &usecase.AdminIdentity{AdminUserID: "admin-1", Role: "read_only"}, nil
	}))
	router.POST("/admin/monitored-accounts", RequireAdminRole(usecase.RoleSuperadmin, usecase.RoleOps), func(c *gin.Context) {
		t.Fatal("read_only must never reach a mutation handler")
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
