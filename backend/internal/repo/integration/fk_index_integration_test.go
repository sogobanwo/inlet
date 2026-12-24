//go:build integration

package repo_test

import (
	"sort"
	"testing"
)

// acceptedUnindexedForeignKeys lists foreign keys that deliberately have no
// usable index, each with the reason. Anything else without an index fails the
// test below. This exists because of an OPS-2 finding: an unindexed
// webhook_events.transaction_id (ON DELETE SET NULL) made bulk deletes of
// transactions effectively never finish at 10M rows.
//
// Keys are "table|col1,col2" with the columns sorted.
var acceptedUnindexedForeignKeys = map[string]string{
	"deposit_routes|chain_id":                   "only scanned when a whole chain is deleted",
	"merkle_batches|anchor_chain_id":            "only scanned when a whole chain is deleted",
	"merkle_proofs|merkle_batch_id":             "only scanned when a merkle batch is deleted, which does not happen",
	"webhook_events|merkle_batch_id":            "only scanned when a merkle batch is deleted, which does not happen",
	"transactions|asset_id,chain_id":            "only scanned when an asset is deleted; assets are deactivated, never deleted",
	"reconciliation_cases|assigned_admin_id":    "only scanned when a staff account is deleted; staff are deactivated (RESTRICT)",
	"reconciliation_cases|resolved_by_admin_id": "only scanned when a staff account is deleted; staff are deactivated (RESTRICT)",
	"transactions|chain_id,deposit_route_id":    "covered by the partial idx_transactions_route: an equality lookup on deposit_route_id implies NOT NULL, so the planner can use it (this query is conservative about partial indexes)",
}

func TestForeignKeys_AreIndexedOrDeliberatelyNot(t *testing.T) {
	db := openTestDB(t)

	rows, err := db.Query(`
		SELECT c.conrelid::regclass::text,
		       string_agg(a.attname, ',' ORDER BY a.attname),
		       c.confrelid::regclass::text
		FROM pg_constraint c
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
		WHERE c.contype = 'f'
		  AND NOT EXISTS (SELECT 1 FROM pg_index i
		                  WHERE i.indrelid = c.conrelid AND i.indpred IS NULL AND i.indkey[0] = c.conkey[1])
		GROUP BY c.oid, c.conrelid, c.confrelid`)
	if err != nil {
		t.Fatalf("query unindexed foreign keys: %v", err)
	}
	defer rows.Close()

	found := map[string]string{}
	for rows.Next() {
		var table, cols, ref string
		if err := rows.Scan(&table, &cols, &ref); err != nil {
			t.Fatalf("scan: %v", err)
		}
		found[table+"|"+cols] = ref
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	var unexpected []string
	for key, ref := range found {
		if _, ok := acceptedUnindexedForeignKeys[key]; !ok {
			unexpected = append(unexpected, key+" -> "+ref)
		}
	}
	sort.Strings(unexpected)
	for _, u := range unexpected {
		t.Errorf("foreign key %s has no supporting index. Add an index in a migration, or add it to acceptedUnindexedForeignKeys with the reason it is safe", u)
	}

	// Keep the allowlist honest: an entry that is now indexed (or whose
	// constraint is gone) must be removed.
	var stale []string
	for key := range acceptedUnindexedForeignKeys {
		if _, ok := found[key]; !ok {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, s := range stale {
		t.Errorf("allowlist entry %q is stale: that foreign key is now indexed or no longer exists; delete the entry", s)
	}
}
