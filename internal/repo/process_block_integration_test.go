//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func s(v string) *string { return &v }

func mkTransfer(fx fixture, txHash string, eventIndex int, amount string) entity.Transfer {
	return entity.Transfer{
		ChainID:            fx.ChainID,
		MonitoredAccountID: fx.MonitoredAccountID,
		AssetID:            fx.AssetID,
		TxHash:             txHash,
		EventIndex:         eventIndex,
		From:               "GFROM000000000000000000000000000000000000000000000000000000",
		To:                 "GACCOUNT_PLACEHOLDER",
		AmountRaw:          amount,
	}
}

// --- Acceptance criterion 3: every transfer to a monitored address is
// recorded even when routing fails (FR-ING-2 / T14). ---
func TestProcessBlock_RecordsUnroutedTransfer(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil) // no route configured at all

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())

	transfer := mkTransfer(fx, "unroutedtxhash000000000000000000000000000000000000000000000000", 0, "100000000")
	transfer.MonitoredAccountID = fx.MonitoredAccountID

	err := in.ProcessBlock(context.Background(), fx.ChainID, 1, "blockhash0001", []entity.Transfer{transfer})
	if err != nil {
		t.Fatalf("ProcessBlock: %v", err)
	}

	var routeID sql.NullString
	var status string
	err = db.QueryRow(`SELECT deposit_route_id, status FROM transactions WHERE chain_id = $1 AND tx_hash = $2`,
		fx.ChainID, transfer.TxHash).Scan(&routeID, &status)
	if err != nil {
		t.Fatalf("row not found — unrouted transfer was NOT recorded: %v", err)
	}
	if routeID.Valid {
		t.Fatalf("expected NULL deposit_route_id (unrouted), got %s", routeID.String)
	}
	if status != "pending" {
		t.Fatalf("expected status pending, got %s", status)
	}

	// Same-commit check: cursor moved too.
	var height int64
	if err := db.QueryRow(`SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1`, fx.ChainID).Scan(&height); err != nil {
		t.Fatalf("cursor row missing: %v", err)
	}
	if height != 1 {
		t.Fatalf("expected cursor at height 1, got %d", height)
	}
}

// --- Acceptance criterion 2: cursor updates in the same commit as inserts,
// proven via a forced mid-block failure. ---
func TestProcessBlock_FailingInsert_RollsBackEverything(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())

	good := mkTransfer(fx, "goodtxhash0000000000000000000000000000000000000000000000000000", 0, "100000000")
	// Second transfer references a nonexistent asset_id — the composite FK
	// (asset_id, chain_id) will reject it, forcing InsertTransfer to fail
	// partway through the block.
	bad := mkTransfer(fx, "badtxhash00000000000000000000000000000000000000000000000000000", 0, "100000000")
	bad.AssetID = "00000000-0000-0000-0000-000000000000"

	err := in.ProcessBlock(context.Background(), fx.ChainID, 5, "blockhash0005", []entity.Transfer{good, bad})
	if err == nil {
		t.Fatal("expected ProcessBlock to fail on the bad transfer, got nil error")
	}

	// The GOOD transfer must NOT be visible — atomicity, not best-effort.
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM transactions WHERE chain_id = $1 AND tx_hash = $2`,
		fx.ChainID, good.TxHash).Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows for the good transfer after rollback, got %d — partial commit occurred", count)
	}

	// Cursor must NOT have advanced past its seeded value (0).
	var height int64
	if err := db.QueryRow(`SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1`, fx.ChainID).Scan(&height); err != nil {
		t.Fatalf("query: %v", err)
	}
	if height != 0 {
		t.Fatalf("expected cursor unchanged at 0 after rollback, got %d", height)
	}
}

// --- Acceptance criterion 1: kill -9 mid-block -> restart -> zero
// duplicates, no gaps.
//
// We simulate the crash at the transport level: open a transaction, insert
// one transfer, then sever the connection WITHOUT commit or explicit
// rollback. This is what an OS-level SIGKILL actually produces from
// Postgres's point of view — the server detects the dropped connection and
// rolls the transaction back itself. A literal subprocess-SIGKILL variant
// would be more end-to-end, but this exercises the exact same server-side
// recovery path and doesn't require a second test binary.
func TestProcessBlock_CrashMidBlock_ReplayIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)

	transfers := []entity.Transfer{
		mkTransfer(fx, "crashtxhash000000000000000000000000000000000000000000000000000", 0, "100000000"),
		mkTransfer(fx, "crashtxhash000000000000000000000000000000000000000000000000000", 1, "200000000"),
	}

	// --- Simulate the crash via a real server-side kill, not a client Close(). ---
	crashDB, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open crash conn: %v", err)
	}
	defer crashDB.Close()

	tx, err := crashDB.Begin()
	if err != nil {
		t.Fatalf("begin crash tx: %v", err)
	}

	var backendPID int
	if err := tx.QueryRow(`SELECT pg_backend_pid()`).Scan(&backendPID); err != nil {
		t.Fatalf("get backend pid: %v", err)
	}

	_, err = tx.Exec(`
		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
			from_address, to_address, amount_raw, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'pending')`,
		fx.ChainID, fx.MonitoredAccountID, fx.AssetID, transfers[0].TxHash, transfers[0].EventIndex,
		transfers[0].From, transfers[0].To, transfers[0].AmountRaw)
	if err != nil {
		t.Fatalf("crash-sim insert: %v", err)
	}

	// Kill the backend from a SEPARATE connection, with no commit and no
	// client-side rollback — this is the actual crash. The connection dies
	// server-side immediately; further use of tx/crashDB for it will error,
	// which is expected — we don't touch it again.
	if _, err := db.Exec(`SELECT pg_terminate_backend($1)`, backendPID); err != nil {
		t.Fatalf("pg_terminate_backend: %v", err)
	}

	// Wait deterministically for the backend to actually disappear rather
	// than guessing with a fixed sleep.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var alive int
		if err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE pid = $1`, backendPID).Scan(&alive); err == nil && alive == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("backend %d did not terminate in time", backendPID)
		}
		time.Sleep(50 * time.Millisecond)
	}

	var preCrashCount int
	if err := db.QueryRow(`SELECT count(*) FROM transactions WHERE chain_id = $1 AND tx_hash = $2`,
		fx.ChainID, transfers[0].TxHash).Scan(&preCrashCount); err != nil {
		t.Fatalf("query: %v", err)
	}
	if preCrashCount != 0 {
		t.Fatalf("expected the killed transaction's insert to be invisible, found %d rows", preCrashCount)
	}

	// --- "Restart": replay the SAME block from the unchanged cursor. ---
	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())

	if err := in.ProcessBlock(context.Background(), fx.ChainID, 9, "blockhash0009", transfers); err != nil {
		t.Fatalf("ProcessBlock (replay 1): %v", err)
	}
	if err := in.ProcessBlock(context.Background(), fx.ChainID, 9, "blockhash0009", transfers); err != nil {
		t.Fatalf("ProcessBlock (replay 2): %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM transactions WHERE chain_id = $1 AND tx_hash = $2`,
		fx.ChainID, transfers[0].TxHash).Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected exactly 2 rows (one per event_index) after replay, got %d — duplicates or gaps", count)
	}

	var height int64
	if err := db.QueryRow(`SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1`, fx.ChainID).Scan(&height); err != nil {
		t.Fatalf("query: %v", err)
	}
	if height != 9 {
		t.Fatalf("expected cursor at 9, got %d", height)
	}
}
