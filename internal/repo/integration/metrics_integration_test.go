//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"

	"github.com/lib/pq"

	"github.com/jes-labs/inlet/internal/metrics"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func execOrFatal(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func findChain(snap metrics.Snapshot, name string) (metrics.ChainSample, bool) {
	for _, c := range snap.Chains {
		if c.Name == name {
			return c, true
		}
	}
	return metrics.ChainSample{}, false
}

func TestMetricsSource_ChainAgeBlockTimeHaltAndActiveFilter(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	src := metrics.NewDBSource(db)
	ctx := context.Background()

	var name string
	if err := db.QueryRow(`SELECT name FROM chains WHERE id = $1`, fx.ChainID).Scan(&name); err != nil {
		t.Fatalf("read chain name: %v", err)
	}
	execOrFatal(t, db, `UPDATE chains SET block_time_seconds = 7 WHERE id = $1`, fx.ChainID)
	execOrFatal(t, db, `UPDATE chain_sync_status SET cursor_advanced_at = now() - interval '10 minutes' WHERE chain_id = $1`, fx.ChainID)

	snap, err := src.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	c, ok := findChain(snap, name)
	if !ok {
		t.Fatalf("chain %q missing from the snapshot", name)
	}
	if c.CursorAgeSeconds < 600 || c.CursorAgeSeconds > 660 || c.BlockTimeSeconds != 7 || c.Halted {
		t.Fatalf("unexpected sample: %+v", c)
	}

	execOrFatal(t, db, `UPDATE chain_sync_status SET sync_status = 'halted', last_error = 'halted by admin: test' WHERE chain_id = $1`, fx.ChainID)
	snap, _ = src.Snapshot(ctx)
	if c, _ := findChain(snap, name); !c.Halted {
		t.Fatalf("a halted chain must report halted, got %+v", c)
	}

	// An inactive chain would otherwise page forever; it must not be exported.
	execOrFatal(t, db, `UPDATE chains SET active = false WHERE id = $1`, fx.ChainID)
	snap, _ = src.Snapshot(ctx)
	if _, ok := findChain(snap, name); ok {
		t.Fatal("an inactive chain must not be exported")
	}
}

// The SLA gauge must ignore terminal cases and assigned cases, or the first
// write-off (which leaves the transfer unrouted forever) would page permanently.
func TestMetricsSource_ReconciliationIgnoresAssignedAndTerminalCases(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	adminID := seedAdminUser(t, db)
	pg := repo.NewPostgres(db)
	src := metrics.NewDBSource(db)
	ctx := context.Background()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}

	const hour = 3600.0
	a := seedUnroutedTransfer(t, db, fx) // 400h old, will stay open
	b := seedUnroutedTransfer(t, db, fx) // 410h old, will be written off
	execOrFatal(t, db, `UPDATE transactions SET created_at = now() - interval '400 hours' WHERE id = $1`, a)
	execOrFatal(t, db, `UPDATE transactions SET created_at = now() - interval '410 hours' WHERE id = $1`, b)

	oldest := func() float64 {
		snap, err := src.Snapshot(ctx)
		if err != nil {
			t.Fatalf("Snapshot: %v", err)
		}
		return snap.Reconciliation.OldestUnassignedAgeSeconds
	}

	if got := oldest(); got < 410*hour-60 {
		t.Fatalf("both rows are unassigned, expected the oldest to be ~410h, got %.0fs", got)
	}

	inTx := func(fn func(tx usecase.AdminMutationTx)) {
		t.Helper()
		tx, err := pg.BeginAdminMutationTx(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback() }()
		fn(tx)
		if err := tx.Commit(); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}

	var caseA string
	inTx(func(tx usecase.AdminMutationTx) {
		var err error
		if caseA, err = tx.OpenReconciliationCase(ctx, meta, a); err != nil {
			t.Fatalf("open case a: %v", err)
		}
		caseB, err := tx.OpenReconciliationCase(ctx, meta, b)
		if err != nil {
			t.Fatalf("open case b: %v", err)
		}
		if err := tx.WriteOffReconciliationCase(ctx, meta, caseB, "sender unreachable"); err != nil {
			t.Fatalf("write off b: %v", err)
		}
	})

	// b is terminal: it stays unrouted in the view but must no longer count.
	if got := oldest(); got < 400*hour-60 || got >= 409*hour {
		t.Fatalf("a written-off row must be ignored; expected ~400h, got %.0fs", got)
	}

	// a is open but assigned: a human owns it, so the SLA no longer applies.
	inTx(func(tx usecase.AdminMutationTx) {
		if err := tx.AssignReconciliationCase(ctx, meta, caseA, adminID); err != nil {
			t.Fatalf("assign a: %v", err)
		}
	})
	if got := oldest(); got >= 399*hour {
		t.Fatalf("an assigned case must be ignored; got %.0fs", got)
	}
}

// svc_metrics must read the three views and nothing else: no customer PII, no
// RPC endpoints (which may embed provider keys), no transfers.
func TestMetricsRole_CanReadTheViewsAndNothingElse(t *testing.T) {
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		t.Skip("DATABASE_URL not set")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	u.User = url.UserPassword("svc_metrics", "metrics_secret_change_me")
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatalf("open as svc_metrics: %v", err)
	}
	defer db.Close()

	snap, err := metrics.NewDBSource(db).Snapshot(context.Background())
	if err != nil {
		t.Fatalf("svc_metrics must be able to read every view: %v", err)
	}
	_ = snap

	for _, table := range []string{"transactions", "users", "chains", "admin_users", "webhook_endpoints", "api_keys"} {
		_, err := db.Exec(`SELECT 1 FROM ` + table + ` LIMIT 1`)
		var pqErr *pq.Error
		if !errors.As(err, &pqErr) || pqErr.Code != "42501" {
			t.Errorf("svc_metrics must be denied on %s (42501), got %v", table, err)
		}
	}
}
