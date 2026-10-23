package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// Reuses strPtr, decodeList and healthAdmin from admin_health_handlers_test.go.

// fakeCustomerReader implements usecase.AdminReader.
type fakeCustomerReader struct {
	customers []entity.Customer
	listErr   error
	gotFilter usecase.CustomerFilter

	detail *entity.CustomerDetail
	getErr error
	gotID  string

	calls int
}

func (f *fakeCustomerReader) ListReconciliationQueue(context.Context) ([]entity.ReconciliationQueueItem, error) {
	return nil, nil
}

func (f *fakeCustomerReader) ListChainHealth(context.Context) ([]entity.ChainHealth, error) {
	return nil, nil
}

func (f *fakeCustomerReader) ListWebhookHealth(context.Context) ([]entity.WebhookEndpointHealth, error) {
	return nil, nil
}

func (f *fakeCustomerReader) ListCustomers(_ context.Context, filter usecase.CustomerFilter) ([]entity.Customer, error) {
	f.calls++
	f.gotFilter = filter
	return f.customers, f.listErr
}

func (f *fakeCustomerReader) GetCustomer(_ context.Context, id string) (*entity.CustomerDetail, error) {
	f.calls++
	f.gotID = id
	return f.detail, f.getErr
}

var (
	kycCreated = time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC)
	kycUpdated = time.Date(2026, 10, 2, 10, 0, 0, 0, time.UTC)
)

func getCustomers(reader *fakeCustomerReader, target string, identity *usecase.AdminIdentity) (int, string) {
	h := &AdminHandlers{Reader: reader}
	c, rec := newGinTestContext(http.MethodGet, target, nil)
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.listCustomers(c)
	return rec.Code, rec.Body.String()
}

func getCustomerByID(reader *fakeCustomerReader, id string, identity *usecase.AdminIdentity) (int, string) {
	h := &AdminHandlers{Reader: reader}
	c, rec := newGinTestContext(http.MethodGet, "/admin/customers/"+id, nil)
	c.Params = gin.Params{gin.Param{Key: "id", Value: id}}
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.getCustomer(c)
	return rec.Code, rec.Body.String()
}

func callSetKYC(tx *fakeAdminMutationTx, id string, body []byte, identity *usecase.AdminIdentity) (int, string) {
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}
	c, rec := newGinTestContext(http.MethodPost, "/admin/customers/"+id+"/kyc-status", body)
	c.Params = gin.Params{gin.Param{Key: "id", Value: id}}
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.setCustomerKYCStatus(c)
	return rec.Code, rec.Body.String()
}

// --- set kyc status ---

func TestSetCustomerKYCStatus_Success_Returns204AndPassesArgsThrough(t *testing.T) {
	var gotAdmin, gotCustomer, gotNote string
	var gotStatus usecase.KYCStatus
	tx := &fakeAdminMutationTx{setCustomerKYCStatusFn: func(_ context.Context, meta usecase.AdminMutationMeta, customerID string, status usecase.KYCStatus, note string) error {
		gotAdmin, gotCustomer, gotStatus, gotNote = meta.AdminUserID, customerID, status, note
		return nil
	}}

	code, _ := callSetKYC(tx, "cust-1", []byte(`{"status":"verified","note":"  docs reviewed  "}`), healthAdmin)

	if code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", code)
	}
	if gotAdmin != "admin-1" || gotCustomer != "cust-1" || gotStatus != usecase.KYCVerified || gotNote != "docs reviewed" {
		t.Fatalf("unexpected args: admin=%q customer=%q status=%q note=%q", gotAdmin, gotCustomer, gotStatus, gotNote)
	}
}

func TestSetCustomerKYCStatus_EveryVocabularyValueIsAccepted(t *testing.T) {
	for _, want := range usecase.KYCStatuses {
		t.Run(string(want), func(t *testing.T) {
			var got usecase.KYCStatus
			tx := &fakeAdminMutationTx{setCustomerKYCStatusFn: func(_ context.Context, _ usecase.AdminMutationMeta, _ string, status usecase.KYCStatus, _ string) error {
				got = status
				return nil
			}}

			code, _ := callSetKYC(tx, "cust-1", []byte(fmt.Sprintf(`{"status":%q}`, string(want))), healthAdmin)

			if code != http.StatusNoContent || got != want {
				t.Fatalf("expected 204 and status %q, got %d / %q", want, code, got)
			}
		})
	}
}

func TestSetCustomerKYCStatus_MissingIdentity_Returns401(t *testing.T) {
	called := false
	tx := &fakeAdminMutationTx{setCustomerKYCStatusFn: func(context.Context, usecase.AdminMutationMeta, string, usecase.KYCStatus, string) error {
		called = true
		return nil
	}}

	code, _ := callSetKYC(tx, "cust-1", []byte(`{"status":"verified"}`), nil)

	if code != http.StatusUnauthorized || called {
		t.Fatalf("expected 401 and no mutation, got %d (called=%v)", code, called)
	}
}

func TestSetCustomerKYCStatus_InvalidInput_Returns400AndNeverMutates(t *testing.T) {
	cases := map[string]string{
		"not json":          `{bad`,
		"empty body":        ``,
		"no status":         `{}`,
		"empty status":      `{"status":""}`,
		"wrong case":        `{"status":"Verified"}`,
		"leading space":     `{"status":" verified"}`,
		"trailing space":    `{"status":"verified "}`,
		"unknown value":     `{"status":"approved"}`,
		"sql-ish value":     `{"status":"verified'; DROP TABLE users;--"}`,
		"status wrong type": `{"status":1}`,
		"note too long":     `{"status":"verified","note":"` + strings.Repeat("x", maxKYCNoteLength+1) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			tx := &fakeAdminMutationTx{setCustomerKYCStatusFn: func(context.Context, usecase.AdminMutationMeta, string, usecase.KYCStatus, string) error {
				called = true
				return nil
			}}

			code, _ := callSetKYC(tx, "cust-1", []byte(body), healthAdmin)

			if code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", code)
			}
			if called {
				t.Fatal("the mutation must not be reached with invalid input")
			}
		})
	}
}

func TestSetCustomerKYCStatus_InvalidStatusMessageListsTheVocabulary(t *testing.T) {
	code, body := callSetKYC(&fakeAdminMutationTx{}, "cust-1", []byte(`{"status":"approved"}`), healthAdmin)

	if code != http.StatusBadRequest || !strings.Contains(body, usecase.KYCStatusList()) {
		t.Fatalf("expected 400 naming %q, got %d %s", usecase.KYCStatusList(), code, body)
	}
}

func TestSetCustomerKYCStatus_ErrorMapping(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"invalid status from the mutation", usecase.ErrInvalidKYCStatus, http.StatusBadRequest},
		{"customer not found", usecase.ErrCustomerNotFound, http.StatusNotFound},
		{"unchanged", usecase.ErrKYCStatusUnchanged, http.StatusConflict},
		{"wrapped sentinel still maps", fmt.Errorf("set kyc: %w", usecase.ErrCustomerNotFound), http.StatusNotFound},
		{"unexpected error", errors.New("boom: pq connection refused"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeAdminMutationTx{setCustomerKYCStatusFn: func(context.Context, usecase.AdminMutationMeta, string, usecase.KYCStatus, string) error {
				return tc.err
			}}

			code, body := callSetKYC(tx, "cust-1", []byte(`{"status":"verified"}`), healthAdmin)

			if code != tc.want {
				t.Fatalf("expected %d, got %d (%s)", tc.want, code, body)
			}
			if tc.want == http.StatusInternalServerError && (strings.Contains(body, "boom") || strings.Contains(body, "pq")) {
				t.Fatalf("internal error text leaked: %s", body)
			}
		})
	}
}

// --- list ---

func TestListCustomers_Success_MapsFields(t *testing.T) {
	reader := &fakeCustomerReader{customers: []entity.Customer{
		{ID: "u-1", Email: "a@example.com", OrgName: strPtr("Acme"), KYCStatus: "verified", CreatedAt: kycCreated, UpdatedAt: kycUpdated},
		{ID: "u-2", Email: "b@example.com", KYCStatus: "pending", CreatedAt: kycCreated, UpdatedAt: kycCreated},
	}}

	code, body := getCustomers(reader, "/admin/customers", healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", code, body)
	}
	got := decodeList(t, body)
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}
	want := map[string]any{
		"id": "u-1", "email": "a@example.com", "org_name": "Acme", "kyc_status": "verified",
		"created_at": "2026-10-01T09:30:00Z", "updated_at": "2026-10-02T10:00:00Z",
	}
	for k, v := range want {
		if got[0][k] != v {
			t.Errorf("first customer: %s = %v, want %v", k, got[0][k], v)
		}
	}
	if _, present := got[1]["org_name"]; present {
		t.Errorf("a customer without an org name must omit the key, got %v", got[1]["org_name"])
	}
}

func TestListCustomers_Empty_ReturnsEmptyArrayNotNull(t *testing.T) {
	code, body := getCustomers(&fakeCustomerReader{}, "/admin/customers", healthAdmin)

	if code != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Fatalf("expected 200 and [], got %d %q", code, body)
	}
}

func TestListCustomers_DefaultsAndFilterPassThrough(t *testing.T) {
	reader := &fakeCustomerReader{}
	if code, _ := getCustomers(reader, "/admin/customers", healthAdmin); code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if f := reader.gotFilter; f.KYCStatus != nil || f.Limit != defaultCustomerPageSize || f.Offset != 0 {
		t.Fatalf("unexpected defaults: %+v", f)
	}

	reader = &fakeCustomerReader{}
	if code, _ := getCustomers(reader, "/admin/customers?kyc_status=rejected&limit=10&offset=20", healthAdmin); code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	f := reader.gotFilter
	if f.KYCStatus == nil || *f.KYCStatus != usecase.KYCRejected || f.Limit != 10 || f.Offset != 20 {
		t.Fatalf("filter not passed through: %+v", f)
	}
}

func TestListCustomers_InvalidQuery_Returns400WithoutReading(t *testing.T) {
	for _, q := range []string{
		"kyc_status=approved", "kyc_status=Verified", "limit=0", "limit=201", "limit=abc",
		"offset=-1", "offset=abc", "offset=1000001",
	} {
		t.Run(q, func(t *testing.T) {
			reader := &fakeCustomerReader{}

			code, _ := getCustomers(reader, "/admin/customers?"+q, healthAdmin)

			if code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", code)
			}
			if reader.calls != 0 {
				t.Fatal("reader must not be called with an invalid query")
			}
		})
	}
}

func TestListCustomers_ReaderError_Returns500WithoutLeaking(t *testing.T) {
	code, body := getCustomers(&fakeCustomerReader{listErr: errors.New("boom: pq connection refused")}, "/admin/customers", healthAdmin)

	if code != http.StatusInternalServerError || strings.Contains(body, "boom") || strings.Contains(body, "pq") {
		t.Fatalf("expected a clean 500, got %d %s", code, body)
	}
}

func TestListCustomers_MissingIdentity_Returns401WithoutReading(t *testing.T) {
	reader := &fakeCustomerReader{}

	code, _ := getCustomers(reader, "/admin/customers", nil)

	if code != http.StatusUnauthorized || reader.calls != 0 {
		t.Fatalf("expected 401 and no read, got %d (calls=%d)", code, reader.calls)
	}
}

// --- get ---

func TestGetCustomer_Success_IncludesWalletCount(t *testing.T) {
	reader := &fakeCustomerReader{detail: &entity.CustomerDetail{
		Customer:    entity.Customer{ID: "u-1", Email: "a@example.com", KYCStatus: "pending", CreatedAt: kycCreated, UpdatedAt: kycUpdated},
		WalletCount: 3,
	}}

	code, body := getCustomerByID(reader, "u-1", healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", code, body)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("response is not a JSON object: %v", err)
	}
	if reader.gotID != "u-1" || got["id"] != "u-1" || got["wallet_count"] != float64(3) || got["kyc_status"] != "pending" {
		t.Fatalf("unexpected response: id=%q %v", reader.gotID, got)
	}
}

func TestGetCustomer_NotFound_Returns404(t *testing.T) {
	for name, reader := range map[string]*fakeCustomerReader{
		"sentinel":      {getErr: usecase.ErrCustomerNotFound},
		"nil, no error": {},
	} {
		t.Run(name, func(t *testing.T) {
			code, _ := getCustomerByID(reader, "nope", healthAdmin)
			if code != http.StatusNotFound {
				t.Fatalf("expected 404, got %d", code)
			}
		})
	}
}

func TestGetCustomer_ReaderError_Returns500WithoutLeaking(t *testing.T) {
	code, body := getCustomerByID(&fakeCustomerReader{getErr: errors.New("boom: pq connection refused")}, "u-1", healthAdmin)

	if code != http.StatusInternalServerError || strings.Contains(body, "boom") || strings.Contains(body, "pq") {
		t.Fatalf("expected a clean 500, got %d %s", code, body)
	}
}

func TestGetCustomer_MissingIdentity_Returns401WithoutReading(t *testing.T) {
	reader := &fakeCustomerReader{}

	code, _ := getCustomerByID(reader, "u-1", nil)

	if code != http.StatusUnauthorized || reader.calls != 0 {
		t.Fatalf("expected 401 and no read, got %d (calls=%d)", code, reader.calls)
	}
}
