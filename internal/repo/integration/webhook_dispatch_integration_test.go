//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// newTestWebhookServer returns a TLS test server plus a matching client —
// ClaimAndDeliver enforces HTTPS unconditionally (IMPLEMENTATION.md §10),
// independent of the injected httpClient's transport, so a plain
// httptest.NewServer (HTTP) silently trips the scheme check before ever
// dialing out. That's why several of these tests were passing for the
// wrong reason: retry-then-terminal-fail looks identical whether the
// cause is a real 5xx or the scheme rejection short-circuiting first.
func newTestWebhookServer(handler http.HandlerFunc) (*httptest.Server, *http.Client) {
	srv := httptest.NewTLSServer(handler)
	client := srv.Client()
	client.Timeout = 2 * time.Second
	return srv, client
}

func seedWebhookEndpoint(t *testing.T, db *sql.DB, userID, url string, active bool) (endpointID, secret string) {
	t.Helper()
	secret = "whsec_test_" + uuid.NewString()
	if err := db.QueryRow(`
		INSERT INTO webhook_endpoints (user_id, url, signing_secret, active)
		VALUES ($1, $2, $3, $4) RETURNING id`,
		userID, url, secret, active).Scan(&endpointID); err != nil {
		t.Fatalf("seed webhook endpoint: %v", err)
	}
	return endpointID, secret
}

func seedWebhookEvent(t *testing.T, db *sql.DB, endpointID string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`
		INSERT INTO webhook_events (webhook_endpoint_id, event_type, payload)
		VALUES ($1, 'tx.confirmed', '{"demo":true}') RETURNING id`,
		endpointID).Scan(&id); err != nil {
		t.Fatalf("seed webhook event: %v", err)
	}
	return id
}

// clearPendingWebhookEvents sweeps any PRE-EXISTING pending webhook_events
// rows out of the way before a dispatcher test runs. ClaimDueWebhook is the
// first query in this codebase that intentionally claims "whatever's
// globally due" rather than being scoped to one test's own fixture — every
// earlier test in this package (ING-6's confirmation-poller tests) inserts
// real pending rows targeting fake unresolvable hostnames
// (client.test.invalid) that were harmless until something actually tried
// to dispatch them. Safe to mutate here: Go tests in this package run
// sequentially, so every earlier test has already completed its own
// assertions by the time a dispatcher test runs.
func clearPendingWebhookEvents(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`UPDATE webhook_events SET delivery_status = 'failed' WHERE delivery_status = 'pending'`); err != nil {
		t.Fatalf("clear pending webhook_events: %v", err)
	}
}

// TestDispatcher_TwoReplicas_NoDoubleDelivery is WHK-2's core claim: two
// dispatcher instances racing against the SAME due event must deliver it
// exactly once, proven under a real concurrent race (mirrors this
// session's established pattern for FOR UPDATE SKIP LOCKED claims).
func TestDispatcher_TwoReplicas_NoDoubleDelivery(t *testing.T) {
	db := openTestDB(t)
	clearPendingWebhookEvents(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	var deliveryCount int32
	// TestDispatcher_TwoReplicas_NoDoubleDelivery
	srv, client := newTestWebhookServer(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&deliveryCount, 1)
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	endpointID, _ := seedWebhookEndpoint(t, db, userID, srv.URL, true)
	seedWebhookEvent(t, db, endpointID)
	pg1 := repo.NewPostgres(db, repo.WithHTTPClient(client))
	pg2 := repo.NewPostgres(db, repo.WithHTTPClient(client))
	d1 := usecase.NewWebhookDispatcher(pg1, testLogger())
	d2 := usecase.NewWebhookDispatcher(pg2, testLogger())

	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(2)
	go func() { defer wg.Done(); <-start; _, _, _, _ = d1.RunOnce(context.Background()) }()
	go func() { defer wg.Done(); <-start; _, _, _, _ = d2.RunOnce(context.Background()) }()
	close(start)
	wg.Wait()

	if got := atomic.LoadInt32(&deliveryCount); got != 1 {
		t.Fatalf("expected exactly 1 HTTP delivery across both replicas, got %d", got)
	}

	var status string
	var deliveredAt sql.NullTime
	if err := db.QueryRow(`SELECT delivery_status, delivered_at FROM webhook_events WHERE webhook_endpoint_id = $1`, endpointID).
		Scan(&status, &deliveredAt); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "delivered" || !deliveredAt.Valid {
		t.Fatalf("expected delivered_status=delivered with delivered_at set, got status=%s delivered_at.Valid=%v", status, deliveredAt.Valid)
	}
}

// TestDispatcher_SuccessMarksDelivered proves the plain 2xx path directly.
func TestDispatcher_SuccessMarksDelivered(t *testing.T) {
	db := openTestDB(t)
	clearPendingWebhookEvents(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	// TestDispatcher_SuccessMarksDelivered
	srv, client := newTestWebhookServer(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Inlet-Signature") == "" {
			t.Error("expected X-Inlet-Signature header on delivery")
		}
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	endpointID, _ := seedWebhookEndpoint(t, db, userID, srv.URL, true)
	eventID := seedWebhookEvent(t, db, endpointID)
	pg := repo.NewPostgres(db, repo.WithHTTPClient(client))
	d := usecase.NewWebhookDispatcher(pg, testLogger())

	delivered, retried, failed, err := d.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if delivered != 1 || retried != 0 || failed != 0 {
		t.Fatalf("expected delivered=1 retried=0 failed=0, got delivered=%d retried=%d failed=%d", delivered, retried, failed)
	}

	var status string
	if err := db.QueryRow(`SELECT delivery_status FROM webhook_events WHERE id = $1`, eventID).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "delivered" {
		t.Fatalf("expected delivered, got %s", status)
	}
}

// TestDispatcher_BackoffProgressionToTerminalFailed proves the full
// non-2xx path: retry_count/next_retry_at advance per usecase.BackoffSchedule,
// and the 6th attempt (after 5 failures) marks the row terminally failed.
func TestDispatcher_BackoffProgressionToTerminalFailed(t *testing.T) {
	db := openTestDB(t)
	clearPendingWebhookEvents(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	// TestDispatcher_BackoffProgressionToTerminalFailed
	srv, client := newTestWebhookServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()
	endpointID, _ := seedWebhookEndpoint(t, db, userID, srv.URL, true)
	eventID := seedWebhookEvent(t, db, endpointID)
	pg := repo.NewPostgres(db, repo.WithHTTPClient(client))
	d := usecase.NewWebhookDispatcher(pg, testLogger())

	for attempt := 0; attempt < len(usecase.BackoffSchedule); attempt++ {
		// Force next_retry_at into the past so RunOnce claims it immediately
		// rather than waiting for the real backoff delay.
		if _, err := db.Exec(`UPDATE webhook_events SET next_retry_at = now() - interval '1 second' WHERE id = $1`, eventID); err != nil {
			t.Fatalf("force retry-ready: %v", err)
		}

		delivered, retried, failedTerminal, err := d.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("RunOnce attempt %d: %v", attempt, err)
		}
		if delivered != 0 || failedTerminal != 0 || retried != 1 {
			t.Fatalf("attempt %d: expected retried=1, got delivered=%d retried=%d failedTerminal=%d", attempt, delivered, retried, failedTerminal)
		}

		var status string
		var retryCount int
		if err := db.QueryRow(`SELECT delivery_status, retry_count FROM webhook_events WHERE id = $1`, eventID).Scan(&status, &retryCount); err != nil {
			t.Fatalf("query: %v", err)
		}
		if status != "pending" {
			t.Fatalf("attempt %d: expected still pending, got %s", attempt, status)
		}
		if retryCount != attempt+1 {
			t.Fatalf("attempt %d: expected retry_count=%d, got %d", attempt, attempt+1, retryCount)
		}
	}

	// One more failure past the schedule length must be terminal.
	if _, err := db.Exec(`UPDATE webhook_events SET next_retry_at = now() - interval '1 second' WHERE id = $1`, eventID); err != nil {
		t.Fatalf("force retry-ready: %v", err)
	}
	delivered, retried, failedTerminal, err := d.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("terminal RunOnce: %v", err)
	}
	if delivered != 0 || retried != 0 || failedTerminal != 1 {
		t.Fatalf("expected failedTerminal=1, got delivered=%d retried=%d failedTerminal=%d", delivered, retried, failedTerminal)
	}

	var status string
	if err := db.QueryRow(`SELECT delivery_status FROM webhook_events WHERE id = $1`, eventID).Scan(&status); err != nil {
		t.Fatalf("query: %v", err)
	}
	if status != "failed" {
		t.Fatalf("expected terminal status failed, got %s", status)
	}
}

// TestDispatcher_DeactivatedEndpoint_NeverClaimed proves an inactive
// endpoint's events are never attempted at all — distinct from "dead but
// active" (the T20c scenario below).
func TestDispatcher_DeactivatedEndpoint_NeverClaimed(t *testing.T) {
	db := openTestDB(t)
	clearPendingWebhookEvents(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	called := false
	// TestDispatcher_DeactivatedEndpoint_NeverClaimed
	srv, client := newTestWebhookServer(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	endpointID, _ := seedWebhookEndpoint(t, db, userID, srv.URL, false)
	seedWebhookEvent(t, db, endpointID)
	pg := repo.NewPostgres(db, repo.WithHTTPClient(client))
	d := usecase.NewWebhookDispatcher(pg, testLogger())

	delivered, retried, failedTerminal, err := d.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if delivered+retried+failedTerminal != 0 {
		t.Fatalf("expected nothing claimed for a deactivated endpoint, got delivered=%d retried=%d failedTerminal=%d", delivered, retried, failedTerminal)
	}
	if called {
		t.Fatal("deactivated endpoint must never receive a delivery attempt")
	}
}

// TestAdminVWebhookHealth_ReflectsDeadEndpoint is the real T20c-mirroring
// criterion: a live-but-failing endpoint drives admin_v_webhook_health's
// failed/pending/oldest_pending_at columns, proven against the real view.
func TestAdminVWebhookHealth_ReflectsDeadEndpoint(t *testing.T) {
	db := openTestDB(t)
	clearPendingWebhookEvents(t, db)
	userID, _ := seedSecondWalletUser(t, db)

	// TestAdminVWebhookHealth_ReflectsDeadEndpoint
	deadSrv, client := newTestWebhookServer(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	defer deadSrv.Close()
	endpointID, _ := seedWebhookEndpoint(t, db, userID, deadSrv.URL, true)
	eventID := seedWebhookEvent(t, db, endpointID)
	pg := repo.NewPostgres(db, repo.WithHTTPClient(client))
	d := usecase.NewWebhookDispatcher(pg, testLogger())

	if _, _, _, err := d.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	var pending, failed, delivered int64
	if err := db.QueryRow(`
		SELECT pending, failed, delivered FROM admin_v_webhook_health WHERE endpoint_id = $1`,
		endpointID).Scan(&pending, &failed, &delivered); err != nil {
		t.Fatalf("query admin_v_webhook_health: %v", err)
	}
	if pending != 1 || failed != 0 || delivered != 0 {
		t.Fatalf("after 1 failed attempt (still retrying), expected pending=1 failed=0 delivered=0, got pending=%d failed=%d delivered=%d", pending, failed, delivered)
	}

	// Drive it to terminal failure and confirm the view updates accordingly.
	for i := 0; i < len(usecase.BackoffSchedule); i++ {
		if _, err := db.Exec(`UPDATE webhook_events SET next_retry_at = now() - interval '1 second' WHERE id = $1`, eventID); err != nil {
			t.Fatalf("force retry-ready: %v", err)
		}
		if _, _, _, err := d.RunOnce(context.Background()); err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
	}

	if err := db.QueryRow(`
		SELECT pending, failed, delivered FROM admin_v_webhook_health WHERE endpoint_id = $1`,
		endpointID).Scan(&pending, &failed, &delivered); err != nil {
		t.Fatalf("query admin_v_webhook_health after terminal: %v", err)
	}
	if pending != 0 || failed != 1 || delivered != 0 {
		t.Fatalf("after terminal failure, expected pending=0 failed=1 delivered=0, got pending=%d failed=%d delivered=%d", pending, failed, delivered)
	}
}
