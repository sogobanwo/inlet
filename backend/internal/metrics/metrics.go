// Package metrics publishes the runbook gauges (IMPLEMENTATION.md section 12)
// read from the admin monitoring views. It exports raw ages only: thresholds
// live in the alert rules (ops/alerts), so tuning never needs a redeploy.
package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const queryTimeout = 5 * time.Second

// Terminal reconciliation cases stay in admin_v_reconciliation_queue forever:
// a write-off never routes the transfer. They must not count towards the SLA,
// or the first write-off would page permanently.
const openCaseFilter = `COALESCE(case_status, '') NOT IN ('resolved', 'written_off')`

const chainSQL = `
SELECT name,
       EXTRACT(EPOCH FROM cursor_age)::float8,
       block_time_seconds,
       COALESCE(sync_status = 'halted', false)
FROM admin_v_chain_health
WHERE active AND cursor_age IS NOT NULL`

const webhookSQL = `
SELECT endpoint_id::text,
       pending,
       failed,
       COALESCE(EXTRACT(EPOCH FROM now() - oldest_pending_at), 0)::float8
FROM admin_v_webhook_health
WHERE active`

const reconciliationSQL = `
SELECT count(*) FILTER (WHERE ` + openCaseFilter + `),
       COALESCE(max(age) FILTER (WHERE assigned_admin_id IS NULL AND ` + openCaseFilter + `), 0)::float8
FROM admin_v_reconciliation_queue`

type ChainSample struct {
	Name             string
	CursorAgeSeconds float64
	BlockTimeSeconds int
	Halted           bool
}

type WebhookSample struct {
	EndpointID              string
	Pending                 int64
	Failed                  int64
	OldestPendingAgeSeconds float64
}

type ReconciliationSample struct {
	OpenItems                  int64
	OldestUnassignedAgeSeconds float64
}

type Snapshot struct {
	Chains         []ChainSample
	Webhooks       []WebhookSample
	Reconciliation ReconciliationSample
}

// Source returns a point-in-time reading of the views.
type Source interface {
	Snapshot(ctx context.Context) (Snapshot, error)
}

// DBSource reads the views. Connect it as svc_metrics (SELECT on the three
// views only).
type DBSource struct{ db *sql.DB }

func NewDBSource(db *sql.DB) *DBSource { return &DBSource{db: db} }

func (s *DBSource) Snapshot(ctx context.Context) (Snapshot, error) {
	var snap Snapshot

	rows, err := s.db.QueryContext(ctx, chainSQL)
	if err != nil {
		return Snapshot{}, fmt.Errorf("chain health: %w", err)
	}
	for rows.Next() {
		var c ChainSample
		if err := rows.Scan(&c.Name, &c.CursorAgeSeconds, &c.BlockTimeSeconds, &c.Halted); err != nil {
			_ = rows.Close()
			return Snapshot{}, fmt.Errorf("chain health scan: %w", err)
		}
		snap.Chains = append(snap.Chains, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Snapshot{}, fmt.Errorf("chain health rows: %w", err)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx, webhookSQL)
	if err != nil {
		return Snapshot{}, fmt.Errorf("webhook health: %w", err)
	}
	for rows.Next() {
		var w WebhookSample
		if err := rows.Scan(&w.EndpointID, &w.Pending, &w.Failed, &w.OldestPendingAgeSeconds); err != nil {
			_ = rows.Close()
			return Snapshot{}, fmt.Errorf("webhook health scan: %w", err)
		}
		snap.Webhooks = append(snap.Webhooks, w)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return Snapshot{}, fmt.Errorf("webhook health rows: %w", err)
	}
	_ = rows.Close()

	if err := s.db.QueryRowContext(ctx, reconciliationSQL).Scan(
		&snap.Reconciliation.OpenItems, &snap.Reconciliation.OldestUnassignedAgeSeconds); err != nil {
		return Snapshot{}, fmt.Errorf("reconciliation queue: %w", err)
	}
	return snap, nil
}

var (
	chainCursorAge = prometheus.NewDesc("inlet_chain_cursor_age_seconds",
		"Seconds since the chain's ingest cursor last advanced (admin_v_chain_health.cursor_age). Active chains only.",
		[]string{"chain"}, nil)
	chainBlockTime = prometheus.NewDesc("inlet_chain_block_time_seconds",
		"Expected seconds between blocks (chains.block_time_seconds).",
		[]string{"chain"}, nil)
	chainHalted = prometheus.NewDesc("inlet_chain_halted",
		"1 when ingestion for the chain is halted (deliberately or by sustained failure), else 0.",
		[]string{"chain"}, nil)

	webhookOldestPending = prometheus.NewDesc("inlet_webhook_oldest_pending_age_seconds",
		"Age of the oldest pending webhook event for an active endpoint; 0 when nothing is pending.",
		[]string{"endpoint_id"}, nil)
	webhookPending = prometheus.NewDesc("inlet_webhook_pending_events",
		"Pending webhook events for an active endpoint.", []string{"endpoint_id"}, nil)
	webhookFailed = prometheus.NewDesc("inlet_webhook_failed_events",
		"Terminally failed webhook events for an active endpoint (the customer's replay list).",
		[]string{"endpoint_id"}, nil)

	reconOpenItems = prometheus.NewDesc("inlet_reconciliation_open_items",
		"Unrouted transfers whose reconciliation case is not resolved or written off.", nil, nil)
	reconOldestUnassigned = prometheus.NewDesc("inlet_reconciliation_oldest_unassigned_age_seconds",
		"Age of the oldest open unrouted transfer with no assigned admin; 0 when there is none.", nil, nil)

	lastSuccess = prometheus.NewDesc("inlet_exporter_last_success_timestamp_seconds",
		"Unix time of the last scrape that read every view successfully.", nil, nil)
	scrapeError = prometheus.NewDesc("inlet_exporter_error",
		"Emitted as an invalid metric when a view cannot be read, which fails the scrape.", nil, nil)
)

// Collector reads the views on every scrape, so values are never stale. If any
// view cannot be read the whole scrape FAILS (HTTP 500) instead of serving a
// partial or old picture: an alert that silently reads zero is worse than one
// that goes loud. InletMetricsStale then covers the exporter being unhealthy.
type Collector struct {
	src Source
	now func() time.Time
}

func NewCollector(src Source) *Collector { return &Collector{src: src, now: time.Now} }

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		chainCursorAge, chainBlockTime, chainHalted,
		webhookOldestPending, webhookPending, webhookFailed,
		reconOpenItems, reconOldestUnassigned, lastSuccess, scrapeError,
	} {
		ch <- d
	}
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()

	snap, err := c.src.Snapshot(ctx)
	if err != nil {
		ch <- prometheus.NewInvalidMetric(scrapeError, fmt.Errorf("read monitoring views: %w", err))
		return
	}

	for _, s := range snap.Chains {
		halted := 0.0
		if s.Halted {
			halted = 1
		}
		ch <- prometheus.MustNewConstMetric(chainCursorAge, prometheus.GaugeValue, s.CursorAgeSeconds, s.Name)
		ch <- prometheus.MustNewConstMetric(chainBlockTime, prometheus.GaugeValue, float64(s.BlockTimeSeconds), s.Name)
		ch <- prometheus.MustNewConstMetric(chainHalted, prometheus.GaugeValue, halted, s.Name)
	}
	for _, w := range snap.Webhooks {
		ch <- prometheus.MustNewConstMetric(webhookOldestPending, prometheus.GaugeValue, w.OldestPendingAgeSeconds, w.EndpointID)
		ch <- prometheus.MustNewConstMetric(webhookPending, prometheus.GaugeValue, float64(w.Pending), w.EndpointID)
		ch <- prometheus.MustNewConstMetric(webhookFailed, prometheus.GaugeValue, float64(w.Failed), w.EndpointID)
	}
	ch <- prometheus.MustNewConstMetric(reconOpenItems, prometheus.GaugeValue, float64(snap.Reconciliation.OpenItems))
	ch <- prometheus.MustNewConstMetric(reconOldestUnassigned, prometheus.GaugeValue, snap.Reconciliation.OldestUnassignedAgeSeconds)
	ch <- prometheus.MustNewConstMetric(lastSuccess, prometheus.GaugeValue, float64(c.now().Unix()))
}
