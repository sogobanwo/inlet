//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func seedRoute(t *testing.T, db *sql.DB, fx fixture, memoType, memo *string, active bool) string {
	t.Helper()
	var id string
	err := db.QueryRow(`
		INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo, active)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		fx.MonitoredAccountID, fx.ChainID, fx.WalletID, memoType, memo, active).Scan(&id)
	if err != nil {
		t.Fatalf("seed route: %v", err)
	}
	return id
}

func derefS(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// TestResolveRoute_ContractSQLMatchesReference proves the ingest hot path
// (single SQL query, run inside the block transaction, per ING-4) and the
// reference implementation (usecase.Ingest.ResolveRoute, full fetch +
// in-memory precedence — already contract-tested in isolation by
// usecase.TestResolveRoutePrecedence) agree on every case in that same
// precedence table, against real seeded rows.
func TestResolveRoute_ContractSQLMatchesReference(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)

	wildcardID := seedRoute(t, db, fx, nil, nil, true)
	exactID := seedRoute(t, db, fx, s("id"), s("1001"), true)
	_ = seedRoute(t, db, fx, s("id"), s("2002"), false) // inactive — must be ignored by both paths

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())

	cases := []struct {
		name           string
		memoType, memo *string
		want           string
	}{
		{"exact pair beats wildcard", s("id"), s("1001"), exactID},
		{"no memo -> wildcard only", nil, nil, wildcardID},
		{"unknown memo -> wildcard", s("id"), s("9999"), wildcardID},
		{"inactive exact is skipped -> wildcard", s("id"), s("2002"), wildcardID},
		{"type mismatch is not a match -> wildcard", s("text"), s("1001"), wildcardID},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, tc.memoType, tc.memo)
			if err != nil {
				t.Fatalf("reference resolver: %v", err)
			}

			btx, err := pg.BeginBlockTx(ctx)
			if err != nil {
				t.Fatalf("begin block tx: %v", err)
			}
			defer btx.Rollback()

			sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, tc.memoType, tc.memo)
			if err != nil {
				t.Fatalf("SQL resolver: %v", err)
			}

			if (refID == nil) != (sqlID == nil) {
				t.Fatalf("disagreement on match/no-match: reference=%v sql=%v", derefS(refID), derefS(sqlID))
			}
			if refID != nil && *refID != *sqlID {
				t.Fatalf("disagreement on which route: reference=%s sql=%s", *refID, *sqlID)
			}
			if sqlID == nil || *sqlID != tc.want {
				t.Fatalf("expected route %s, got %v", tc.want, derefS(sqlID))
			}
		})
	}
}

// seedSecondAccount adds a second monitored_account under the SAME chain as
// fx, reusing its wallet — for testing that route resolution is correctly
// scoped per-account and doesn't leak across accounts sharing a chain.
func seedSecondAccount(t *testing.T, db *sql.DB, fx fixture) string {
	t.Helper()
	var acctID string
	err := db.QueryRow(`
		INSERT INTO monitored_accounts (chain_id, address) VALUES ($1, $2) RETURNING id`,
		fx.ChainID, "GACCOUNT2"+uuid.NewString()[:8]).Scan(&acctID)
	if err != nil {
		t.Fatalf("seed second account: %v", err)
	}
	return acctID
}

// TestResolveRoute_ContractSQLMatchesReference_WithDistractors strengthens
// the base contract test: multiple active routes exist on the account, and
// resolution must still pick the correct one, not merely the only one.
func TestResolveRoute_ContractSQLMatchesReference_WithDistractors(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)

	wildcardID := seedRoute(t, db, fx, nil, nil, true)
	exactID := seedRoute(t, db, fx, s("id"), s("1001"), true)
	_ = seedRoute(t, db, fx, s("id"), s("3003"), true)   // distractor: different memo, active
	_ = seedRoute(t, db, fx, s("text"), s("1001"), true) // distractor: same memo value, different type
	_ = seedRoute(t, db, fx, s("id"), s("2002"), false)  // distractor: matching memo, inactive

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	// Requesting exactly (id, 1001) among all these distractors must still
	// resolve to exactID, not the type-mismatched or inactive lookalikes.
	refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}

	if refID == nil || *refID != exactID {
		t.Fatalf("reference resolver picked wrong route among distractors: got %v want %s", derefS(refID), exactID)
	}
	if sqlID == nil || *sqlID != exactID {
		t.Fatalf("SQL resolver picked wrong route among distractors: got %v want %s", derefS(sqlID), exactID)
	}
	_ = wildcardID // present as a distractor too; must lose to the exact match
}

// TestResolveRoute_CrossAccountIsolation proves a route on one account never
// resolves for a request against a different account, even with an
// identical memo — the ingest path is per-account-scoped by construction,
// and this pins that down so a future refactor can't silently weaken the
// WHERE clause without a test failing.
func TestResolveRoute_CrossAccountIsolation(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	acctB := seedSecondAccount(t, db, fx)

	seedRoute(t, db, fx, s("id"), s("1001"), true) // route belongs to fx.MonitoredAccountID only

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	// Same memo, but requested against Account B, which has no routes.
	refID, err := in.ResolveRoute(ctx, acctB, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID != nil {
		t.Fatalf("reference resolver leaked a route across accounts: got %s", *refID)
	}

	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, acctB, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}
	if sqlID != nil {
		t.Fatalf("SQL resolver leaked a route across accounts: got %s", *sqlID)
	}
}

// TestResolveRoute_MemoIsByteExact_NeverCaseFolded pins FR-RTE-4 down at the
// database layer, not just as a Go-level assumption: a route configured
// with a lowercase memo must NOT match an incoming memo that differs only
// in case. If deposit_routes.memo were ever given a case-insensitive
// collation or citext type, this is what would catch it.
func TestResolveRoute_MemoIsByteExact_NeverCaseFolded(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	wildcardID := seedRoute(t, db, fx, nil, nil, true)
	seedRoute(t, db, fx, s("text"), s("mixedcase123"), true) // lowercase, on file

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	// Incoming memo differs only in case from the configured route.
	refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("text"), s("MixedCase123"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID == nil || *refID != wildcardID {
		t.Fatalf("reference resolver case-folded the memo match: got %v, expected fallback to wildcard %s", derefS(refID), wildcardID)
	}

	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, s("text"), s("MixedCase123"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}
	if sqlID == nil || *sqlID != wildcardID {
		t.Fatalf("SQL resolver case-folded the memo match (DB collation issue?): got %v, expected fallback to wildcard %s", derefS(sqlID), wildcardID)
	}

	// Exact-case match must still succeed — proves this isn't just broken
	// matching in general, only case-insensitivity specifically.
	refID2, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("text"), s("mixedcase123"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID2 == nil || *refID2 == wildcardID {
		t.Fatalf("exact-case memo should have matched the configured route, not fallen back to wildcard")
	}
}

// TestResolveRoute_NoRoutesAtAll_ContractAgrees covers the account with zero
// configured routes through the direct dual-resolver check, complementing
// TestProcessBlock_RecordsUnroutedTransfer which only proves it indirectly
// via the full insert path.
func TestResolveRoute_NoRoutesAtAll_ContractAgrees(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil) // no routes seeded at all

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID != nil {
		t.Fatalf("expected nil with zero routes configured, got %s", *refID)
	}

	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}
	if sqlID != nil {
		t.Fatalf("expected nil with zero routes configured, got %s", *sqlID)
	}
}

// TestResolveRoute_InactiveWildcard_NoExactMatch_ReturnsNil covers a
// deactivated whole-account route (e.g. an off-boarded customer, per T15b's
// deactivate-don't-delete convention) with no exact match available. Must
// resolve to nil, not fall through to the inactive wildcard.
func TestResolveRoute_InactiveWildcard_NoExactMatch_ReturnsNil(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	seedRoute(t, db, fx, nil, nil, false) // wildcard, but inactive

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID != nil {
		t.Fatalf("reference resolver matched an inactive wildcard: got %s", *refID)
	}

	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}
	if sqlID != nil {
		t.Fatalf("SQL resolver matched an inactive wildcard: got %s", *sqlID)
	}
}

// TestResolveRoute_InactiveWildcard_ExactMatchStillResolves is the mirror
// case: deactivating the account's fallback route must not break resolution
// for customers who DO have a specific, active exact-match route.
func TestResolveRoute_InactiveWildcard_ExactMatchStillResolves(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	seedRoute(t, db, fx, nil, nil, false) // wildcard, inactive
	exactID := seedRoute(t, db, fx, s("id"), s("1001"), true)

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())
	ctx := context.Background()

	refID, err := in.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("reference resolver: %v", err)
	}
	if refID == nil || *refID != exactID {
		t.Fatalf("expected exact match %s despite inactive wildcard, got %v", exactID, derefS(refID))
	}

	btx, err := pg.BeginBlockTx(ctx)
	if err != nil {
		t.Fatalf("begin block tx: %v", err)
	}
	defer btx.Rollback()
	sqlID, err := btx.ResolveRoute(ctx, fx.MonitoredAccountID, s("id"), s("1001"))
	if err != nil {
		t.Fatalf("SQL resolver: %v", err)
	}
	if sqlID == nil || *sqlID != exactID {
		t.Fatalf("expected exact match %s despite inactive wildcard, got %v", exactID, derefS(sqlID))
	}
}
