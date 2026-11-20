//go:build loadtest

package loadtest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

const insertPendingSQL = `
	INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id, tx_hash, event_index,
	                          from_address, to_address, amount_raw, status, block_height)
	SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::text || g::text, 0,
	       '` + fromAddr + `', '` + toAddr + `', 1000000, 'pending', $6::bigint - (g % 1000)
	FROM generate_series(1, $7::int) g`

func chainTip(t *testing.T, chainID string) int64 {
	t.Helper()
	return queryInt(t, `SELECT COALESCE(max(block_height), 0) FROM transactions WHERE chain_id = $1`, chainID)
}

// TestBloat_PartialIndexUnderChurn repeats the poller's life cycle on one chain:
// rows arrive pending and are flipped to confirmed, which removes them from
// idx_transactions_pending (its predicate is status = 'pending'). With
// autovacuum off, the dead index entries pile up. Each round records the index
// size, dead tuples and the cost and plan of the poller's read path, and the
// test fails if the planner abandons the partial index. A VACUUM at the end
// shows what a healthy autovacuum would have prevented.
//
// Environment: LOADTEST_CHURN_ROUNDS (default 10), LOADTEST_CHURN_ROWS (default 50000).
func TestBloat_PartialIndexUnderChurn(t *testing.T) {
	rounds := envInt("LOADTEST_CHURN_ROUNDS", 10)
	perRound := envInt("LOADTEST_CHURN_ROWS", 50000)
	ch := loadChains(t)[0]
	r := ch.routes[0]
	tag := "churn-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-"

	mustExec(t, `ALTER TABLE transactions SET (autovacuum_enabled = false)`)
	t.Cleanup(func() { _, _ = testDB.Exec(`ALTER TABLE transactions RESET (autovacuum_enabled)`) })
	t.Cleanup(func() {
		deleteTagged(t, r.id, tag)
		_, _ = testDB.Exec(`VACUUM transactions`)
	})

	rep.addf("## Partial-index bloat under churn")
	rep.addf("")
	rep.addf("Autovacuum disabled on transactions for this test. Each round inserts %d pending rows on %s and flips them to confirmed; the measured query is the poller's read path (pending rows with a block height).", perRound, ch.name)
	rep.addf("")
	rep.addf("| step | idx_transactions_pending | dead tuples (approx) | read exec ms | indexes used | seq scans | shared hit | shared read |")
	rep.addf("|---|---:|---:|---:|---|---|---:|---:|")

	sample := func(label string) {
		_, _ = testDB.Exec(`SELECT pg_stat_force_next_flush()`)
		idx := queryString(t, `SELECT pg_size_pretty(pg_relation_size('idx_transactions_pending'))`)
		dead := queryInt(t, `SELECT COALESCE(n_dead_tup, 0) FROM pg_stat_user_tables WHERE relname = 'transactions'`)
		f := explain(t, `SELECT count(*) FROM transactions WHERE chain_id = $1 AND status = 'pending' AND block_height IS NOT NULL`, ch.id)
		rep.addf("| %s | %s | %d | %.1f | %s | %s | %.0f | %.0f |", label, idx, dead, f.ExecMs, keys(f.Indexes), keys(f.SeqScans), f.SharedHit, f.SharedRead)
		if !f.Indexes["idx_transactions_pending"] || f.SeqScans["transactions"] {
			t.Errorf("%s: the planner left the partial index (indexes: %s, seq scans: %s)", label, keys(f.Indexes), keys(f.SeqScans))
		}
	}

	sample("baseline")
	tip := chainTip(t, ch.id)
	for round := 1; round <= rounds; round++ {
		mustExec(t, insertPendingSQL, ch.id, r.accountID, r.id, ch.assetID, fmt.Sprintf("%s%d-", tag, round), tip, perRound)
		mustExec(t, `UPDATE transactions SET status = 'confirmed', confirmations = 1
		             WHERE chain_id = $1 AND status = 'pending' AND tx_hash LIKE $2`, ch.id, fmt.Sprintf("%s%d-%%", tag, round))
		sample(fmt.Sprintf("round %d", round))
	}

	mustExec(t, `VACUUM transactions`)
	sample("after VACUUM")
	rep.addf("")
}

func pollOnce(t *testing.T, query string, tip int64, chainID string) (time.Duration, int64, int) {
	t.Helper()
	lsn0 := queryString(t, `SELECT pg_current_wal_lsn()::text`)
	t0 := time.Now()
	rows, err := testDB.Query(query, tip, 1_000_000_000, chainID)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("poll rows: %v", err)
	}
	rows.Close()
	elapsed := time.Since(t0)
	lsn1 := queryString(t, `SELECT pg_current_wal_lsn()::text`)
	wal := queryInt(t, `SELECT pg_wal_lsn_diff($1::pg_lsn, $2::pg_lsn)::bigint`, lsn1, lsn0)
	return elapsed, wal, n
}

// TestPoller_CostVsPendingSetSize measures one steady-state poller tick at
// growing pending-set sizes, twice: the query as shipped, and the same query
// with a guard that skips rows whose confirmations did not change.
//
// The shipped UPDATE has no such guard, and Postgres writes a new row version
// even when the values are identical, so every tick rewrites every pending
// row. The comparison reports elapsed time, WAL bytes written and rows
// rewritten for both, so the cost (or the lack of one) is measured.
//
// The proposed guard also keeps the flip condition, so a row whose threshold
// is reached without its confirmations changing (for example a lowered
// confirmations_required) still flips.
//
// Environment: LOADTEST_PENDING_SIZES (default 1000,10000,100000).
func TestPoller_CostVsPendingSetSize(t *testing.T) {
	sizes := envInts("LOADTEST_PENDING_SIZES", []int{1000, 10000, 100000})
	chains := loadChains(t)
	ch := chains[len(chains)-1]
	r := ch.routes[0]

	shipped := shippedSQL(t, "PollConfirmations")
	for _, want := range []string{"$1::bigint - t.block_height + 1", "$2::int", "AND t.block_height IS NOT NULL"} {
		if !strings.Contains(shipped, want) {
			t.Fatalf("the shipped PollConfirmations SQL no longer contains %q; update this test's parameter assumptions", want)
		}
	}
	guarded := strings.Replace(shipped, "AND t.block_height IS NOT NULL",
		"AND t.block_height IS NOT NULL AND (t.confirmations <> $1::bigint - t.block_height + 1 OR $1::bigint - t.block_height + 1 >= $2::int)", 1)
	if guarded == shipped {
		t.Fatal("could not build the guarded variant")
	}

	rep.addf("## Poller cost vs pending-set size (one steady-state tick, nothing flips)")
	rep.addf("")
	rep.addf("Tick A warms the rows; tick B is the shipped query at steady state; tick C is the guarded query at steady state.")
	rep.addf("")
	rep.addf("| pending rows | shipped ms | shipped WAL MB | shipped rows rewritten | guarded ms | guarded WAL MB | guarded rows rewritten |")
	rep.addf("|---:|---:|---:|---:|---:|---:|---:|")

	for _, size := range sizes {
		tag := "poll-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-"
		tip := chainTip(t, ch.id)
		t.Cleanup(func() { deleteTagged(t, r.id, tag) })
		mustExec(t, insertPendingSQL, ch.id, r.accountID, r.id, ch.assetID, tag, tip, size)
		mustExec(t, `ANALYZE transactions`)
		polled := queryInt(t, `SELECT count(*) FROM transactions WHERE chain_id = $1 AND status = 'pending' AND block_height IS NOT NULL`, ch.id)

		pollOnce(t, shipped, tip, ch.id) // tick A
		bT, bWAL, bRows := pollOnce(t, shipped, tip, ch.id)
		cT, cWAL, cRows := pollOnce(t, guarded, tip, ch.id)

		rep.addf("| %d | %.0f | %.1f | %d | %.0f | %.1f | %d |",
			polled, ms(bT), float64(bWAL)/1e6, bRows, ms(cT), float64(cWAL)/1e6, cRows)

		if bRows == 0 {
			t.Errorf("size %d: the shipped query rewrote no rows; the assumption behind this test is wrong", size)
		}
		deleteTagged(t, r.id, tag)
		mustExec(t, `VACUUM transactions`)
	}
	rep.addf("")
}
