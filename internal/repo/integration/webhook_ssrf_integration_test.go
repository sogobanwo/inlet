//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// TestDispatcher_SSRFRefusals_TerminalOnFirstAttempt uses repo.NewPostgres
// WITHOUT overriding the http client — the REAL, production
// newSecureWebhookHTTPClient — unlike WHK-2's dispatch tests, which
// intentionally inject a permissive test client to reach a local TLS test
// server. These prove the actual production SSRF policy, end to end.
func TestDispatcher_SSRFRefusals_TerminalOnFirstAttempt(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{"plain http", "http://example.test/hook"},
		{"cloud metadata endpoint", "https://169.254.169.254/latest/meta-data/"},
		{"private 10.x", "https://10.1.2.3/hook"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestDB(t)
			clearPendingWebhookEvents(t, db)
			userID, _ := seedSecondWalletUser(t, db)

			// bypass CreateWebhookEndpoint's own creation-time URL
			// validation, since we specifically want to verify the
			// DELIVERY-time (dispatcher) enforcement, not just the
			// creation-time one.
			var endpointID string
			if err := db.QueryRow(`
				INSERT INTO webhook_endpoints (user_id, url, signing_secret, environment)
				VALUES ($1, $2, 'whsec_test', 'sandbox') RETURNING id`,
				userID, tc.url).Scan(&endpointID); err != nil {
				t.Fatalf("seed endpoint: %v", err)
			}
			var eventID string
			if err := db.QueryRow(`
				INSERT INTO webhook_events (webhook_endpoint_id, event_type, payload)
				VALUES ($1, 'tx.confirmed', '{"demo":true}') RETURNING id`,
				endpointID).Scan(&eventID); err != nil {
				t.Fatalf("seed event: %v", err)
			}

			pg := repo.NewPostgres(db) // real SSRF-safe client, not overridden
			d := usecase.NewWebhookDispatcher(pg, testLogger())

			delivered, retried, failedTerminal, err := d.RunOnce(context.Background())
			if err != nil {
				t.Fatalf("RunOnce: %v", err)
			}
			if delivered != 0 || retried != 0 || failedTerminal != 1 {
				t.Fatalf("expected immediate terminal failure (not retry), got delivered=%d retried=%d failedTerminal=%d",
					delivered, retried, failedTerminal)
			}

			var status string
			var retryCount int
			var reason sql.NullString
			if err := db.QueryRow(`SELECT delivery_status, retry_count, failure_reason FROM webhook_events WHERE id = $1`, eventID).
				Scan(&status, &retryCount, &reason); err != nil {
				t.Fatalf("query: %v", err)
			}
			if status != "failed" {
				t.Fatalf("expected terminal failed on the FIRST attempt, got status=%s retry_count=%d", status, retryCount)
			}
			if retryCount != 1 {
				t.Fatalf("expected exactly 1 recorded attempt (no retry schedule), got retry_count=%d", retryCount)
			}
			if !reason.Valid || reason.String == "" {
				t.Fatal("expected a non-empty failure_reason")
			}
			t.Logf("failure_reason: %s", reason.String)
		})
	}
}
