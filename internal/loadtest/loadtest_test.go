//go:build loadtest

// Package loadtest holds the OPS-2 load and plan checks. It only compiles with
// -tags=loadtest and only runs against the LOAD database (docker compose
// profile "loadtest") seeded by loadtest/seed.sql: these tests write data.
//
//	make loadtest-up && make loadtest-seed ROWS=10000000 PENDING=100000
//	make loadtest
//
// Every test appends to one markdown report, written to loadtest/out/ when the
// run ends, so the baseline numbers come from the tool and not from copying.
package loadtest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

var (
	testDB *sql.DB
	rep    = &report{}
)

// report writes every line to the report file as it is produced, so a crash,
// timeout or killed run keeps everything measured so far.
type report struct {
	mu   sync.Mutex
	f    *os.File
	path string
}

func (r *report) open() {
	dir := os.Getenv("LOADTEST_OUT_DIR")
	if dir == "" {
		dir = filepath.Join("..", "..", "loadtest", "out")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Println("cannot create the report directory, printing the report to stdout instead:", err)
		return
	}
	r.path = filepath.Join(dir, "loadtest-"+time.Now().UTC().Format("20060102T150405Z")+".md")
	f, err := os.Create(r.path)
	if err != nil {
		fmt.Println("cannot create the report file, printing the report to stdout instead:", err)
		r.path = ""
		return
	}
	r.f = f
	fmt.Println("report (written as the run progresses):", r.path)
}

func (r *report) addf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		fmt.Println(line)
		return
	}
	_, _ = r.f.WriteString(line + "\n")
	_ = r.f.Sync()
}

func (r *report) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f != nil {
		_ = r.f.Close()
		fmt.Println("report written to", r.path)
	}
}

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	url := os.Getenv("LOADTEST_DATABASE_URL")
	if url == "" {
		fmt.Println("LOADTEST_DATABASE_URL is not set; skipping the load tests")
		return 0
	}
	// A stuck statement must fail loudly instead of hanging the run for hours.
	if !strings.Contains(url, "statement_timeout") {
		sep := "?"
		if strings.Contains(url, "?") {
			sep = "&"
		}
		url += sep + "statement_timeout=" + strconv.Itoa(int(envDuration("LOADTEST_STATEMENT_TIMEOUT", 30*time.Minute).Milliseconds()))
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		fmt.Println("open database:", err)
		return 2
	}
	defer db.Close()
	db.SetMaxOpenConns(16)
	if err := db.Ping(); err != nil {
		fmt.Println("cannot reach the load database:", err)
		return 2
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM chains WHERE name = 'load-1'`).Scan(&n); err != nil || n == 0 {
		fmt.Println("refusing to run: there is no 'load-1' chain here. Seed the LOAD database first (make loadtest-seed); these tests write data.")
		return 2
	}
	if err := seedIdle(db); err != nil {
		fmt.Println("refusing to run:", err)
		return 2
	}
	testDB = db
	rep.open()
	writeHeader()
	code := m.Run()
	rep.close()
	return code
}

// seedIdle refuses to run against a database whose seed is unfinished or
// that still has long-running work from an earlier run: both make every number
// meaningless (missing indexes, an apparently empty table, competing I/O).
func seedIdle(db *sql.DB) error {
	for _, idx := range []string{"idx_transactions_pending", "idx_transactions_unrouted", "idx_transactions_route", "idx_transactions_chain_block"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1`, idx).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("index %s is missing: the seed is still running or was interrupted. Wait for it to finish, or reset and reseed", idx)
		}
	}
	rows, err := db.Query(`
		SELECT pid, left(query, 60) FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'active'
		  AND (query ILIKE 'INSERT INTO transactions%' OR query ILIKE 'CREATE INDEX%'
		       OR query ILIKE 'VACUUM%' OR query ILIKE 'DELETE FROM transactions%')`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int
		var q string
		if err := rows.Scan(&pid, &q); err != nil {
			return err
		}
		return fmt.Errorf("another session (pid %d) is still running %q: wait for it, or end it with SELECT pg_terminate_backend(%d)", pid, q, pid)
	}
	return rows.Err()
}

func writeHeader() {
	one := func(q string) string {
		var s string
		if err := testDB.QueryRow(q).Scan(&s); err != nil {
			return "unknown"
		}
		return s
	}
	rep.addf("# Inlet load-test report")
	rep.addf("")
	rep.addf("- Run at: %s", time.Now().UTC().Format(time.RFC3339))
	rep.addf("- Go: %s, %d CPUs (client)", runtime.Version(), runtime.NumCPU())
	rep.addf("- PostgreSQL: %s, shared_buffers=%s, work_mem=%s, effective_cache_size=%s",
		one(`SHOW server_version`), one(`SHOW shared_buffers`), one(`SHOW work_mem`), one(`SHOW effective_cache_size`))
	rep.addf("- transactions (estimated rows): %s", one(`SELECT reltuples::bigint::text FROM pg_class WHERE relname = 'transactions'`))
	rep.addf("- transactions table + indexes: %s", one(`SELECT pg_size_pretty(pg_total_relation_size('transactions'))`))
	rep.addf("")
	rep.addf("> A laptop running Docker is a regression baseline, not capacity planning. Compare runs on the same hardware and settings.")
	rep.addf("")
}

// ---------------------------------------------------------------- env helpers

func envInt(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envDuration(name string, def time.Duration) time.Duration {
	if v := os.Getenv(name); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func envInts(name string, def []int) []int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	var out []int
	for _, p := range strings.Split(v, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

// ---------------------------------------------------------------- query helpers

func queryInt(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := testDB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func queryString(t *testing.T, q string, args ...any) string {
	t.Helper()
	var s string
	if err := testDB.QueryRow(q, args...).Scan(&s); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return s
}

func mustExec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := testDB.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	return sorted[idx]
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// ---------------------------------------------------------------- shipped SQL

// shippedSQL returns the exact SQL the application runs for a sqlc query, read
// from the generated code, so a plan check can never test a stale copy.
func shippedSQL(t *testing.T, name string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "repo", "sqlcgen", "query.sql.go"))
	if err != nil {
		t.Fatalf("read the generated sqlc code: %v", err)
	}
	re := regexp.MustCompile("(?s)`-- name: " + regexp.QuoteMeta(name) + " :[a-z]+\n(.*?)`")
	m := re.FindSubmatch(src)
	if m == nil {
		t.Fatalf("query %s not found in the generated sqlc code", name)
	}
	return strings.TrimSpace(string(m[1]))
}

func paramCount(q string) int {
	max := 0
	for _, m := range regexp.MustCompile(`\$(\d+)`).FindAllStringSubmatch(q, -1) {
		if n, _ := strconv.Atoi(m[1]); n > max {
			max = n
		}
	}
	return max
}

// ---------------------------------------------------------------- plans

type planFacts struct {
	Indexes    map[string]bool
	SeqScans   map[string]bool
	Arbiters   map[string]bool
	ExecMs     float64
	Rows       float64
	SharedHit  float64
	SharedRead float64
}

func collectPlan(node map[string]any, f *planFacts) {
	if nt, _ := node["Node Type"].(string); nt == "Seq Scan" {
		rel, _ := node["Relation Name"].(string)
		f.SeqScans[rel] = true
	}
	if idx, ok := node["Index Name"].(string); ok {
		f.Indexes[idx] = true
	}
	if arr, ok := node["Conflict Arbiter Indexes"].([]any); ok {
		for _, a := range arr {
			if s, ok := a.(string); ok {
				f.Arbiters[s] = true
			}
		}
	}
	if kids, ok := node["Plans"].([]any); ok {
		for _, k := range kids {
			if km, ok := k.(map[string]any); ok {
				collectPlan(km, f)
			}
		}
	}
}

// explain runs EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) inside a transaction
// that is always rolled back, so mutating statements leave no trace (they do
// leave dead tuples, which is why the bloat tests use read-only equivalents).
func explain(t *testing.T, query string, args ...any) planFacts {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	tx, err := testDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var raw []byte
	if err := tx.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) "+query, args...).Scan(&raw); err != nil {
		t.Fatalf("explain failed: %v\nquery: %s", err, query)
	}
	var doc []map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc) == 0 {
		t.Fatalf("cannot parse the plan: %v\n%s", err, raw)
	}
	root := doc[0]
	plan, _ := root["Plan"].(map[string]any)
	f := planFacts{Indexes: map[string]bool{}, SeqScans: map[string]bool{}, Arbiters: map[string]bool{}}
	collectPlan(plan, &f)
	f.ExecMs, _ = root["Execution Time"].(float64)
	f.Rows, _ = plan["Actual Rows"].(float64)
	f.SharedHit, _ = plan["Shared Hit Blocks"].(float64)
	f.SharedRead, _ = plan["Shared Read Blocks"].(float64)
	return f
}

func keys(m map[string]bool) string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ", ")
}

// deleteTagged removes synthetic rows this test inserted on one route.
//
// It skips the referential triggers (session_replication_role = replica) on a
// dedicated connection. Nothing references these rows, and with the triggers on
// every deleted row makes Postgres look it up in webhook_events, which has no
// index on transaction_id: at 10M rows a bulk delete then effectively never
// finishes. That missing index is itself a finding, recorded in the report.
func deleteTagged(t *testing.T, routeID, prefix string) {
	t.Helper()
	ctx := context.Background()
	conn, err := testDB.Conn(ctx)
	if err != nil {
		t.Errorf("cleanup: get a connection: %v", err)
		return
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET session_replication_role = replica`); err != nil {
		t.Errorf("cleanup: %v", err)
		return
	}
	defer func() { _, _ = conn.ExecContext(ctx, `RESET session_replication_role`) }()
	res, err := conn.ExecContext(ctx, `DELETE FROM transactions WHERE deposit_route_id = $1 AND tx_hash LIKE $2`, routeID, prefix+"%")
	if err != nil {
		t.Errorf("cleanup delete: %v", err)
		return
	}
	n, _ := res.RowsAffected()
	t.Logf("cleanup removed %d synthetic rows", n)
}

// ---------------------------------------------------------------- fixtures

type routeRef struct{ id, accountID, memo string }

type chainFx struct {
	name       string
	id         string
	assetID    string
	routes     []routeRef
	nextHeight int64
}

// loadChains returns the seeded synthetic chains with their routes and the
// height their cursor was left at.
func loadChains(t *testing.T) []*chainFx {
	t.Helper()
	rows, err := testDB.Query(`
		SELECT c.name, c.id, a.id, s.last_processed_height
		FROM chains c
		JOIN assets a ON a.chain_id = c.id AND a.symbol = 'XLM'
		JOIN chain_sync_status s ON s.chain_id = c.id
		WHERE c.name LIKE 'load-%'
		ORDER BY c.name`)
	if err != nil {
		t.Fatalf("load chains: %v", err)
	}
	var out []*chainFx
	for rows.Next() {
		ch := &chainFx{}
		if err := rows.Scan(&ch.name, &ch.id, &ch.assetID, &ch.nextHeight); err != nil {
			rows.Close()
			t.Fatalf("scan chain: %v", err)
		}
		out = append(out, ch)
	}
	rows.Close()
	if len(out) == 0 {
		t.Fatal("no load chains found; seed the load database first")
	}
	for _, ch := range out {
		rr, err := testDB.Query(`SELECT id, monitored_account_id, memo FROM deposit_routes WHERE chain_id = $1`, ch.id)
		if err != nil {
			t.Fatalf("load routes: %v", err)
		}
		for rr.Next() {
			var r routeRef
			if err := rr.Scan(&r.id, &r.accountID, &r.memo); err != nil {
				rr.Close()
				t.Fatalf("scan route: %v", err)
			}
			ch.routes = append(ch.routes, r)
		}
		rr.Close()
		if len(ch.routes) == 0 {
			t.Fatalf("chain %s has no routes", ch.name)
		}
	}
	return out
}
