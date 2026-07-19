//go:build integration

package repo_test

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// TestPollConfirmations_UsesPartialIndex proves the poll query's planner
// actually chooses idx_transactions_pending rather than a sequential scan.
// This requires a realistically-shaped table: on a near-empty test table the
// planner correctly prefers a seq scan (cheaper for a handful of rows), so a
// naive version of this test would be flaky by construction, not just by
// bad luck. We seed enough non-pending rows to make the partial index's
// selectivity actually pay off, mirroring why the index exists at all.
func TestPollConfirmations_UsesPartialIndex(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)

	seedBulkTransactions(t, db, fx, 2000, "confirmed") // excluded by the partial index
	seedBulkTransactions(t, db, fx, 50, "pending")     // what the poller actually targets

	if _, err := db.Exec(`ANALYZE transactions`); err != nil {
		t.Fatalf("analyze: %v", err)
	}

	rows, err := db.Query(`
		EXPLAIN
		UPDATE transactions t
		SET confirmations = 100::bigint - t.block_height + 1,
		    status = CASE WHEN 100::bigint - t.block_height + 1 >= 1::int
		                  THEN 'confirmed' ELSE 'pending' END
		WHERE t.chain_id = $1 AND t.status = 'pending' AND t.block_height IS NOT NULL
		RETURNING t.id`, fx.ChainID)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()

	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan explain line: %v", err)
		}
		plan.WriteString(line)
		plan.WriteString("\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("explain rows: %v", err)
	}

	planText := plan.String()
	t.Logf("query plan:\n%s", planText)

	if !strings.Contains(planText, "idx_transactions_pending") {
		t.Fatalf("expected plan to use idx_transactions_pending, got:\n%s", planText)
	}
	if strings.Contains(planText, "Seq Scan on transactions") {
		t.Fatalf("expected an index scan, but plan used a sequential scan:\n%s", planText)
	}
}

// seedBulkTransactions inserts n minimal transactions rows with the given
// status, batched via a single multi-row INSERT rather than n round-trips 
// meaningful at n=2000, and keeps this test fast.
func seedBulkTransactions(t *testing.T, db *sql.DB, fx fixture, n int, status string) {
	t.Helper()

	const batchSize = 500
	for start := 0; start < n; start += batchSize {
		end := start + batchSize
		if end > n {
			end = n
		}

		var sb strings.Builder
		sb.WriteString(`INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index, from_address, to_address, amount_raw, status, block_height) VALUES `)
		args := make([]any, 0, (end-start)*10)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteString(",")
			}
			base := len(args)
			fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10)
			args = append(args, fx.ChainID, fx.MonitoredAccountID, fx.AssetID,
				fmt.Sprintf("bulktx%d%s", i, status), 0,
				"GFROM0000000000000000000000000000000000000000000000000000",
				"GTO00000000000000000000000000000000000000000000000000000",
				"1000000", status, int64(100+i))
		}

		if _, err := db.Exec(sb.String(), args...); err != nil {
			t.Fatalf("bulk insert batch [%d,%d): %v", start, end, err)
		}
	}
}
