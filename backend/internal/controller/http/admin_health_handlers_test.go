package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// fakeHealthReader implements usecase.AdminReader for the two health views.
type fakeHealthReader struct {
	chains      []entity.ChainHealth
	chainsErr   error
	webhooks    []entity.WebhookEndpointHealth
	webhooksErr error
	calls       int
}

func (f *fakeHealthReader) ListReconciliationQueue(context.Context) ([]entity.ReconciliationQueueItem, error) {
	return nil, nil
}

func (f *fakeHealthReader) ListChainHealth(context.Context) ([]entity.ChainHealth, error) {
	f.calls++
	return f.chains, f.chainsErr
}

func (f *fakeHealthReader) ListWebhookHealth(context.Context) ([]entity.WebhookEndpointHealth, error) {
	f.calls++
	return f.webhooks, f.webhooksErr
}

func getChainHealth(reader *fakeHealthReader, identity *usecase.AdminIdentity) (int, string) {
	h := &AdminHandlers{Reader: reader}
	c, rec := newGinTestContext(http.MethodGet, "/admin/chain-health", nil)
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.listChainHealth(c)
	return rec.Code, rec.Body.String()
}

func getWebhookHealth(reader *fakeHealthReader, identity *usecase.AdminIdentity) (int, string) {
	h := &AdminHandlers{Reader: reader}
	c, rec := newGinTestContext(http.MethodGet, "/admin/webhook-health", nil)
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.listWebhookHealth(c)
	return rec.Code, rec.Body.String()
}

func (f *fakeHealthReader) ListCustomers(context.Context, usecase.CustomerFilter) ([]entity.Customer, error) {
	return nil, nil
}

func (f *fakeHealthReader) GetCustomer(context.Context, string) (*entity.CustomerDetail, error) {
	return nil, usecase.ErrCustomerNotFound
}

func decodeList(t *testing.T, body string) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("response is not a JSON array: %v (body %s)", err, body)
	}
	return out
}

func strPtr(s string) *string { return &s }
func i64Ptr(n int64) *int64   { return &n }

var healthAdmin = &usecase.AdminIdentity{AdminUserID: "admin-1"}

// --- chain health ---

func TestListChainHealth_Success_MapsFieldsToSnakeCaseJSON(t *testing.T) {
	reader := &fakeHealthReader{chains: []entity.ChainHealth{
		{
			ChainID: "chain-halted", Name: "stellar", Active: true, SyncStatus: "halted",
			LastProcessedHeight: 5319517, LastProcessedBlockHash: strPtr("abc123"),
			CursorAgeSeconds: 33, PendingTransfers: 2, UnroutedTransfers: 3,
			LastError: strPtr("halted by admin: maintenance"),
		},
		{
			ChainID: "chain-healthy", Name: "ethereum", Active: true, SyncStatus: "healthy",
			LastProcessedHeight: 100, CursorAgeSeconds: 4,
		},
	}}

	code, body := getChainHealth(reader, healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", code, body)
	}
	got := decodeList(t, body)
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}

	halted := got[0]
	want := map[string]any{
		"chain_id": "chain-halted", "name": "stellar", "active": true, "sync_status": "halted",
		"last_processed_height": float64(5319517), "last_processed_block_hash": "abc123",
		"cursor_age_seconds": float64(33), "pending_transfers": float64(2), "unrouted_transfers": float64(3),
		"last_error": "halted by admin: maintenance",
	}
	for k, v := range want {
		if halted[k] != v {
			t.Errorf("halted chain: %s = %v, want %v", k, halted[k], v)
		}
	}

	// A healthy chain with no error and no hash must omit both keys, not send null.
	healthy := got[1]
	for _, k := range []string{"last_error", "last_processed_block_hash"} {
		if _, present := healthy[k]; present {
			t.Errorf("healthy chain: %s should be omitted, got %v", k, healthy[k])
		}
	}
	if healthy["pending_transfers"] != float64(0) {
		t.Errorf("zero counts must still be present, got %v", healthy["pending_transfers"])
	}
}

func TestListChainHealth_Empty_ReturnsEmptyArrayNotNull(t *testing.T) {
	code, body := getChainHealth(&fakeHealthReader{}, healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if strings.TrimSpace(body) != "[]" {
		t.Fatalf("expected [], got %q", body)
	}
}

func TestListChainHealth_ReaderError_Returns500WithoutLeaking(t *testing.T) {
	code, body := getChainHealth(&fakeHealthReader{chainsErr: errors.New("boom: pq connection refused")}, healthAdmin)

	if code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", code)
	}
	if strings.Contains(body, "boom") || strings.Contains(body, "pq") {
		t.Fatalf("internal error text leaked: %s", body)
	}
}

func TestListChainHealth_MissingIdentity_Returns401WithoutReading(t *testing.T) {
	reader := &fakeHealthReader{}

	code, _ := getChainHealth(reader, nil)

	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
	if reader.calls != 0 {
		t.Fatal("reader must not be called without an identity")
	}
}

// --- webhook health ---

func TestListWebhookHealth_Success_FormatsOldestPending(t *testing.T) {
	oldest := time.Date(2026, 10, 21, 22, 0, 0, 0, time.UTC)
	reader := &fakeHealthReader{webhooks: []entity.WebhookEndpointHealth{
		{
			EndpointID: "ep-stuck", OwnerEmail: "a@example.com", URL: "https://a.example/hook", Active: true,
			Pending: 4, Failed: 1, Delivered: 9,
			OldestPendingAt: &oldest, OldestPendingAgeSeconds: i64Ptr(120),
		},
		{
			EndpointID: "ep-idle", OwnerEmail: "b@example.com", URL: "https://b.example/hook", Active: true,
			Delivered: 3,
		},
	}}

	code, body := getWebhookHealth(reader, healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", code, body)
	}
	got := decodeList(t, body)
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}

	stuck := got[0]
	want := map[string]any{
		"endpoint_id": "ep-stuck", "owner_email": "a@example.com", "url": "https://a.example/hook",
		"active": true, "pending": float64(4), "failed": float64(1), "delivered": float64(9),
		"oldest_pending_at": "2026-10-21T22:00:00Z", "oldest_pending_age_seconds": float64(120),
	}
	for k, v := range want {
		if stuck[k] != v {
			t.Errorf("stuck endpoint: %s = %v, want %v", k, stuck[k], v)
		}
	}

	// An endpoint with nothing pending has no oldest-pending values: omitted, not zero or null.
	idle := got[1]
	for _, k := range []string{"oldest_pending_at", "oldest_pending_age_seconds"} {
		if _, present := idle[k]; present {
			t.Errorf("idle endpoint: %s should be omitted, got %v", k, idle[k])
		}
	}
	if idle["pending"] != float64(0) {
		t.Errorf("zero counts must still be present, got %v", idle["pending"])
	}
}

func TestListWebhookHealth_Empty_ReturnsEmptyArrayNotNull(t *testing.T) {
	code, body := getWebhookHealth(&fakeHealthReader{}, healthAdmin)

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if strings.TrimSpace(body) != "[]" {
		t.Fatalf("expected [], got %q", body)
	}
}

func TestListWebhookHealth_ReaderError_Returns500WithoutLeaking(t *testing.T) {
	code, body := getWebhookHealth(&fakeHealthReader{webhooksErr: errors.New("boom: pq connection refused")}, healthAdmin)

	if code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", code)
	}
	if strings.Contains(body, "boom") || strings.Contains(body, "pq") {
		t.Fatalf("internal error text leaked: %s", body)
	}
}

func TestListWebhookHealth_MissingIdentity_Returns401WithoutReading(t *testing.T) {
	reader := &fakeHealthReader{}

	code, _ := getWebhookHealth(reader, nil)

	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
	if reader.calls != 0 {
		t.Fatal("reader must not be called without an identity")
	}
}
