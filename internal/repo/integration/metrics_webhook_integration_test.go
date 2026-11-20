//go:build integration

package repo_test

import (
	"context"
	"testing"

	"github.com/jes-labs/inlet/internal/metrics"
)

func findWebhook(snap metrics.Snapshot, id string) (metrics.WebhookSample, bool) {
	for _, w := range snap.Webhooks {
		if w.EndpointID == id {
			return w, true
		}
	}
	return metrics.WebhookSample{}, false
}

func TestMetricsSource_WebhookCountsOldestPendingAndActiveFilter(t *testing.T) {
	db := openTestDB(t)
	src := metrics.NewDBSource(db)
	ctx := context.Background()

	var userID, stuckID, idleID string
	if err := db.QueryRow(`INSERT INTO users (email) VALUES ('metrics-wh-' || gen_random_uuid() || '@example.com') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM users WHERE id = $1`, userID) })

	seedEndpoint := func(url string) string {
		var id string
		if err := db.QueryRow(
			`INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ($1, $2, 'whsec_metrics') RETURNING id`,
			userID, url).Scan(&id); err != nil {
			t.Fatalf("seed endpoint: %v", err)
		}
		return id
	}
	stuckID = seedEndpoint("https://stuck.example/hook")
	idleID = seedEndpoint("https://idle.example/hook")

	// next_retry_at a day away so no dispatcher in the shared test DB claims these.
	seedEvent := func(endpointID, status, age string) {
		t.Helper()
		if _, err := db.Exec(`
			INSERT INTO webhook_events (webhook_endpoint_id, event_type, payload, delivery_status, next_retry_at, created_at)
			VALUES ($1, 'tx.confirmed', '{}'::jsonb, $2, now() + interval '1 day', now() - $3::interval)`,
			endpointID, status, age); err != nil {
			t.Fatalf("seed event: %v", err)
		}
	}
	seedEvent(stuckID, "pending", "3 hours") // the oldest pending
	seedEvent(stuckID, "pending", "5 minutes")
	seedEvent(stuckID, "failed", "30 hours") // terminal: must not count as pending or set the age
	seedEvent(stuckID, "delivered", "40 hours")

	snap, err := src.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	stuck, ok := findWebhook(snap, stuckID)
	if !ok {
		t.Fatalf("endpoint %s missing from the snapshot", stuckID)
	}
	if stuck.Pending != 2 || stuck.Failed != 1 {
		t.Fatalf("expected pending=2 failed=1, got %+v", stuck)
	}
	if stuck.OldestPendingAgeSeconds < 3*3600 || stuck.OldestPendingAgeSeconds > 3*3600+120 {
		t.Fatalf("oldest pending age should be ~3h and ignore failed/delivered rows, got %.0fs", stuck.OldestPendingAgeSeconds)
	}

	// An endpoint with nothing pending reports 0 (not an error, not absent).
	idle, ok := findWebhook(snap, idleID)
	if !ok || idle.Pending != 0 || idle.OldestPendingAgeSeconds != 0 {
		t.Fatalf("an idle endpoint must report zeros, got %+v (present=%v)", idle, ok)
	}

	// Pending events on a deactivated endpoint are never claimed, so they must
	// not page forever: the endpoint drops out of the export.
	if _, err := db.Exec(`UPDATE webhook_endpoints SET active = false WHERE id = $1`, stuckID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	snap, _ = src.Snapshot(ctx)
	if _, ok := findWebhook(snap, stuckID); ok {
		t.Fatal("a deactivated endpoint must not be exported")
	}
}
