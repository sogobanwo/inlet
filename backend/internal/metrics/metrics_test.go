package metrics

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type fakeSource struct {
	snap Snapshot
	err  error
}

func (f fakeSource) Snapshot(context.Context) (Snapshot, error) { return f.snap, f.err }

var fixedNow = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)

// gatherAll collects through a real registry and flattens every gauge to
// "name{label=value,...}" -> value, so tests read like the exposition output.
func gatherAll(t *testing.T, src Source) (map[string]float64, error) {
	t.Helper()
	c := NewCollector(src)
	c.now = func() time.Time { return fixedNow }
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)

	mfs, err := reg.Gather()
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			var labels []string
			for _, l := range m.GetLabel() {
				labels = append(labels, l.GetName()+"="+l.GetValue())
			}
			sort.Strings(labels)
			out[mf.GetName()+"{"+strings.Join(labels, ",")+"}"] = m.GetGauge().GetValue()
		}
	}
	return out, nil
}

func TestCollector_MapsEverySampleToItsGauge(t *testing.T) {
	got, err := gatherAll(t, fakeSource{snap: Snapshot{
		Chains: []ChainSample{
			{Name: "stellar", CursorAgeSeconds: 30, BlockTimeSeconds: 5, Halted: true},
			{Name: "ethereum", CursorAgeSeconds: 8, BlockTimeSeconds: 12},
		},
		Webhooks:       []WebhookSample{{EndpointID: "ep-1", Pending: 4, Failed: 2, OldestPendingAgeSeconds: 3601}},
		Reconciliation: ReconciliationSample{OpenItems: 3, OldestUnassignedAgeSeconds: 176400},
	}})
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	want := map[string]float64{
		"inlet_chain_cursor_age_seconds{chain=stellar}":  30,
		"inlet_chain_block_time_seconds{chain=stellar}":  5,
		"inlet_chain_halted{chain=stellar}":              1,
		"inlet_chain_cursor_age_seconds{chain=ethereum}": 8,
		"inlet_chain_block_time_seconds{chain=ethereum}": 12,
		"inlet_chain_halted{chain=ethereum}":             0,

		"inlet_webhook_oldest_pending_age_seconds{endpoint_id=ep-1}": 3601,
		"inlet_webhook_pending_events{endpoint_id=ep-1}":             4,
		"inlet_webhook_failed_events{endpoint_id=ep-1}":              2,

		"inlet_reconciliation_open_items{}":                    3,
		"inlet_reconciliation_oldest_unassigned_age_seconds{}": 176400,
		"inlet_exporter_last_success_timestamp_seconds{}":      float64(fixedNow.Unix()),
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present=%v), want %v", k, g, ok, v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("expected exactly %d series, got %d: %v", len(want), len(got), got)
	}
}

func TestCollector_EmptySnapshot_StillReportsReconciliationAndLiveness(t *testing.T) {
	got, err := gatherAll(t, fakeSource{})
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	for k := range got {
		if strings.HasPrefix(k, "inlet_chain_") || strings.HasPrefix(k, "inlet_webhook_") {
			t.Errorf("no chains or endpoints exist, but got %s", k)
		}
	}
	if v, ok := got["inlet_reconciliation_oldest_unassigned_age_seconds{}"]; !ok || v != 0 {
		t.Errorf("an empty queue must report 0, got %v (present=%v)", v, ok)
	}
	if _, ok := got["inlet_exporter_last_success_timestamp_seconds{}"]; !ok {
		t.Error("the liveness gauge must be present after a successful read")
	}
}

// A view that cannot be read must FAIL the scrape. Serving zeros or stale
// values would make the lag, backlog and SLA alerts silently resolve.
func TestCollector_ReadError_FailsTheScrapeAndEmitsNothing(t *testing.T) {
	got, err := gatherAll(t, fakeSource{err: errors.New("permission denied for view admin_v_chain_health")})

	if err == nil {
		t.Fatalf("expected the scrape to fail, got metrics: %v", got)
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("the underlying cause should be reported, got %v", err)
	}
}
