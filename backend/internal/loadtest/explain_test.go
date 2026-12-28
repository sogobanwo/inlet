//go:build loadtest

package loadtest

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/jes-labs/inlet/internal/metrics"
)

const (
	fromAddr = "GFROM0000000000000000000000000000000000000000000000000000"
	toAddr   = "GTO00000000000000000000000000000000000000000000000000000"
)

type planCheck struct {
	name string
	sql  string
	args []any

	// Assertions. Anything left empty is report-only.
	noSeqScan  []string // relations that must never be sequentially scanned
	allIndexes []string // every one of these must appear in the plan
	anyIndex   []string // at least one of these must appear in the plan
	arbiter    string   // INSERT .. ON CONFLICT must arbitrate on this index
	note       string   // shown in the report next to the check
}

func TestExplain_HotQueriesStayOnTheirIndexes(t *testing.T) {
	ch := loadChains(t)[0]
	r := ch.routes[0]

	var userID, walletID string
	if err := testDB.QueryRow(`SELECT w.user_id, w.id FROM deposit_routes dr JOIN wallets w ON w.id = dr.wallet_id WHERE dr.id = $1`, r.id).Scan(&userID, &walletID); err != nil {
		t.Fatalf("find the route's customer: %v", err)
	}
	var txID string
	if err := testDB.QueryRow(`SELECT id FROM transactions WHERE chain_id = $1 AND deposit_route_id = $2 LIMIT 1`, ch.id, r.id).Scan(&txID); err != nil {
		t.Fatalf("find a routed transfer: %v", err)
	}
	tip := queryInt(t, `SELECT COALESCE(max(block_height), 0) FROM transactions WHERE chain_id = $1`, ch.id)

	poll := shippedSQL(t, "PollConfirmations")
	listSQL := shippedSQL(t, "ListTransfersForCustomer")

	insertArgs := []any{
		ch.id, r.accountID, r.id, ch.assetID,
		fmt.Sprintf("explain-%d", time.Now().UnixNano()), 0, nil, fromAddr, toAddr,
		"id", r.memo, "1000000", "confirmed", tip, "explain-hash", 1, nil,
	}

	checks := []planCheck{
		{
			name: "ResolveRoute", sql: shippedSQL(t, "ResolveRoute"), args: []any{r.accountID, "id", r.memo},
			note: "small table; report-only",
		},
		{
			name: "InsertTransfer (ON CONFLICT)", sql: shippedSQL(t, "InsertTransfer"), args: insertArgs,
			arbiter: "transactions_chain_id_tx_hash_event_index_key",
		},
		{
			name: "PollConfirmations (nothing flips)", sql: poll, args: []any{tip, 1_000_000_000, ch.id},
			noSeqScan: []string{"transactions"}, anyIndex: []string{"idx_transactions_pending"},
		},
		{
			name: "PollConfirmations (everything flips)", sql: poll, args: []any{tip, 1, ch.id},
			noSeqScan: []string{"transactions"}, anyIndex: []string{"idx_transactions_pending"},
		},
		{
			name: "ListTransfersForCustomer (default page)", sql: listSQL,
			args:      []any{userID, "sandbox", nil, nil, nil, 50, 0},
			noSeqScan: []string{"transactions"}, anyIndex: []string{"idx_transactions_route"},
		},
		{
			name: "ListTransfersForCustomer (memo filter)", sql: listSQL,
			args:      []any{userID, "sandbox", nil, nil, r.memo, 50, 0},
			noSeqScan: []string{"transactions"},
			note:      "idx_transactions_memo is (chain_id, memo) and this query has no chain_id, so it cannot serve it; expect idx_transactions_route plus a filter",
		},
		{
			name: "ListTransfersForCustomer (status filter)", sql: listSQL,
			args:      []any{userID, "sandbox", nil, "pending", nil, 50, 0},
			noSeqScan: []string{"transactions"},
		},
		{
			name: "GetTransferForCustomer", sql: shippedSQL(t, "GetTransferForCustomer"),
			args:      []any{txID, userID, "sandbox"},
			noSeqScan: []string{"transactions"}, anyIndex: []string{"transactions_pkey"},
		},
		{
			name:      "FK lookup when a transaction is deleted (webhook_events.transaction_id)",
			sql:       `UPDATE webhook_events SET transaction_id = NULL WHERE transaction_id = $1`,
			args:      []any{txID},
			noSeqScan: []string{"webhook_events"}, anyIndex: []string{"idx_webhook_events_transaction_id"},
			note: "the lookup Postgres runs for ON DELETE SET NULL once per deleted transaction; without an index each delete scans every event (migration 000016)",
		},
		{
			name: "ActiveEndpointsForDepositRoute (poller, per confirmed transfer)", sql: shippedSQL(t, "ActiveEndpointsForDepositRoute"),
			args: []any{r.id},
			note: "webhook_endpoints is small at this seed (a seq scan is the right plan here), so report-only; it matters as endpoints grow (migration 000017)",
		},
		{
			name: "admin_v_chain_health (API and exporter)", sql: `SELECT * FROM admin_v_chain_health`,
			noSeqScan:  []string{"transactions"},
			allIndexes: []string{"idx_transactions_pending", "idx_transactions_unrouted"},
		},
		{
			name: "admin_v_reconciliation_queue (count)", sql: `SELECT count(*) FROM admin_v_reconciliation_queue`,
			noSeqScan: []string{"transactions"}, anyIndex: []string{"idx_transactions_unrouted"},
		},
		{
			name: "admin_v_reconciliation_queue (full, as the API returns it)", sql: `SELECT * FROM admin_v_reconciliation_queue`,
			note: "the API query has no LIMIT: every unrouted row, including written-off ones, in one response",
		},
		{
			name: "admin_v_webhook_health (exporter, every 15s)", sql: `SELECT * FROM admin_v_webhook_health`,
			note: "aggregates ALL webhook_events; a Seq Scan on webhook_events here is expected and is the cost to watch",
		},
	}

	rep.addf("## Plan verification (EXPLAIN ANALYZE, BUFFERS)")
	rep.addf("")
	rep.addf("| check | exec ms | rows | indexes used | seq scans | shared hit | shared read |")
	rep.addf("|---|---:|---:|---|---|---:|---:|")

	for _, c := range checks {
		c := c
		t.Run(c.name, func(t *testing.T) {
			if n := paramCount(c.sql); n != len(c.args) {
				t.Fatalf("the query takes %d parameters but the check supplies %d: its parameter order changed", n, len(c.args))
			}
			f := explain(t, c.sql, c.args...)
			rep.addf("| %s | %.1f | %.0f | %s | %s | %.0f | %.0f |", c.name, f.ExecMs, f.Rows, keys(f.Indexes), keys(f.SeqScans), f.SharedHit, f.SharedRead)
			if c.note != "" {
				rep.addf("|  | _%s_ |  |  |  |  |  |", c.note)
			}

			for _, rel := range c.noSeqScan {
				if f.SeqScans[rel] {
					t.Errorf("sequential scan on %s; indexes used: %s", rel, keys(f.Indexes))
				}
			}
			for _, idx := range c.allIndexes {
				if !f.Indexes[idx] {
					t.Errorf("expected index %s in the plan; got: %s", idx, keys(f.Indexes))
				}
			}
			if len(c.anyIndex) > 0 {
				found := false
				for _, idx := range c.anyIndex {
					found = found || f.Indexes[idx]
				}
				if !found {
					t.Errorf("expected one of %v in the plan; got: %s", c.anyIndex, keys(f.Indexes))
				}
			}
			if c.arbiter != "" && !f.Arbiters[c.arbiter] {
				t.Errorf("expected ON CONFLICT to arbitrate on %s; got: %s", c.arbiter, keys(f.Arbiters))
			}
		})
	}
	rep.addf("")
}

// The exporter runs these three queries every scrape; this measures what that
// costs at the seeded size.
func TestExporter_SnapshotCost(t *testing.T) {
	src := metrics.NewDBSource(testDB)
	var d []time.Duration
	for i := 0; i < 10; i++ {
		t0 := time.Now()
		if _, err := src.Snapshot(context.Background()); err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		d = append(d, time.Since(t0))
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })

	rep.addf("## Exporter scrape cost")
	rep.addf("")
	rep.addf("Snapshot() reads the three views once per scrape (every 15s): p50 %.1f ms, p95 %.1f ms over %d runs.",
		ms(percentile(d, 50)), ms(percentile(d, 95)), len(d))
	rep.addf("")
}
