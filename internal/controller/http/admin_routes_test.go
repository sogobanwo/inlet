package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jes-labs/inlet/internal/usecase"
)

// --- fakes ---

type fakeAdminMutationTx struct {
	createID      string
	createErr     error
	deactivateErr error
	committed     bool
	rolledBack    bool
	commitErr     error
}

func (f *fakeAdminMutationTx) CreateMonitoredAccount(_ context.Context, _ usecase.AdminMutationMeta, _, _ string) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	return f.createID, nil
}

func (f *fakeAdminMutationTx) DeactivateMonitoredAccount(_ context.Context, _ usecase.AdminMutationMeta, _ string) error {
	return f.deactivateErr
}

func (f *fakeAdminMutationTx) Commit() error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeAdminMutationTx) Rollback() error {
	if !f.committed {
		f.rolledBack = true
	}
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

// withAdminIdentity injects a resolved identity directly into the request
// context, bypassing AdminSessionAuth — these tests target the handlers'
// own logic (request parsing, error mapping, tx lifecycle), not the auth
// middleware, which is tested separately below.
func withAdminIdentity(r *http.Request, id *AdminIdentity) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), adminIdentityKey, id))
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
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1", Role: "ops"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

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
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	// no withAdminIdentity — simulates a request that somehow reached the
	// handler without going through AdminSessionAuth.
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_MissingFields_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "", Address: ""})
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_InvalidJSON_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader([]byte("not json")))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateMonitoredAccount_DuplicateAddress_Returns409(t *testing.T) {
	tx := &fakeAdminMutationTx{createErr: usecase.ErrDuplicateAddress}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	body, _ := json.Marshal(createMonitoredAccountRequest{ChainID: "chain-1", Address: "GADDR"})
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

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
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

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
	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", bytes.NewReader(body))
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.createMonitoredAccount(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// --- deactivateMonitoredAccount ---

func TestDeactivateMonitoredAccount_Success_Returns204(t *testing.T) {
	tx := &fakeAdminMutationTx{}
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}

	req := httptest.NewRequest(http.MethodDelete, "/admin/monitored-accounts/acct-1", nil)
	req.SetPathValue("id", "acct-1")
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.deactivateMonitoredAccount(rec, req)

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

	req := httptest.NewRequest(http.MethodDelete, "/admin/monitored-accounts/nope", nil)
	req.SetPathValue("id", "nope")
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.deactivateMonitoredAccount(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDeactivateMonitoredAccount_MissingID_Returns400(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	req := httptest.NewRequest(http.MethodDelete, "/admin/monitored-accounts/", nil)
	req.SetPathValue("id", "")
	req = withAdminIdentity(req, &AdminIdentity{AdminUserID: "admin-1"})
	rec := httptest.NewRecorder()

	h.deactivateMonitoredAccount(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestDeactivateMonitoredAccount_MissingIdentity_Returns401(t *testing.T) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: &fakeAdminMutationTx{}}}

	req := httptest.NewRequest(http.MethodDelete, "/admin/monitored-accounts/acct-1", nil)
	req.SetPathValue("id", "acct-1")
	rec := httptest.NewRecorder()

	h.deactivateMonitoredAccount(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

// --- AdminSessionAuth middleware ---

func TestAdminSessionAuth_MissingHeader_Returns401(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	mw := AdminSessionAuth(func(context.Context, string) (*AdminIdentity, error) { return nil, nil })(next)

	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if called {
		t.Fatal("next handler must not run without a bearer token")
	}
}

func TestAdminSessionAuth_InvalidToken_Returns401(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not run for an invalid session")
	})
	mw := AdminSessionAuth(func(context.Context, string) (*AdminIdentity, error) { return nil, nil })(next)

	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer bogus-token")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAdminSessionAuth_ValidToken_AttachesIdentityAndCallsNext(t *testing.T) {
	want := &AdminIdentity{AdminUserID: "admin-1", Role: "ops"}
	var gotIdentity *AdminIdentity
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := AdminIdentityFromContext(r.Context())
		if !ok {
			t.Fatal("expected identity in context")
		}
		gotIdentity = id
		w.WriteHeader(http.StatusOK)
	})
	mw := AdminSessionAuth(func(context.Context, string) (*AdminIdentity, error) { return want, nil })(next)

	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if gotIdentity != want {
		t.Fatal("expected the resolved identity to be passed through to the handler")
	}
}

func TestAdminSessionAuth_ValidatorError_Returns500(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not run when validation itself errors")
	})
	mw := AdminSessionAuth(func(context.Context, string) (*AdminIdentity, error) { return nil, errUnexpectedForTest })(next)

	req := httptest.NewRequest(http.MethodPost, "/admin/monitored-accounts", nil)
	req.Header.Set("Authorization", "Bearer some-token")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// --- login ---

type fakeAdminAuther struct {
	token    string
	loginErr error
}

// Only used to satisfy AdminHandlers.Auth's *usecase.AdminService concrete
// type constraint at compile time is not possible here since Auth is typed
// as *usecase.AdminService directly, not an interface — see note below.
//

func (f *fakeAdminAuther) Login(_ context.Context, _, _ string) (string, error) {
	if f.loginErr != nil {
		return "", f.loginErr
	}
	return f.token, nil
}

func TestLogin_Success_Returns200WithToken(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{token: "session-token-abc"}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "correct"})
	req := httptest.NewRequest(http.MethodPost, "/admin/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	h.login(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp loginResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Token != "session-token-abc" {
		t.Fatalf("expected token session-token-abc, got %s", resp.Token)
	}
}

func TestLogin_InvalidCredentials_Returns401(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{loginErr: usecase.ErrInvalidCredentials}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "wrong"})
	req := httptest.NewRequest(http.MethodPost, "/admin/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	h.login(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestLogin_InvalidJSON_Returns400(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{}}

	req := httptest.NewRequest(http.MethodPost, "/admin/login", bytes.NewReader([]byte("not json")))
	rec := httptest.NewRecorder()

	h.login(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestLogin_UnexpectedError_Returns500(t *testing.T) {
	h := &AdminHandlers{Auth: &fakeAdminAuther{loginErr: errUnexpectedForTest}}

	body, _ := json.Marshal(loginRequest{Email: "ops@inlet.example", Password: "x"})
	req := httptest.NewRequest(http.MethodPost, "/admin/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	h.login(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

var errUnexpectedForTest = errUnexpected{}

type errUnexpected struct{}

func (errUnexpected) Error() string { return "unexpected internal failure" }
