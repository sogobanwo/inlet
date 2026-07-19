//go:build integration

package repo_test

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"

	_ "github.com/lib/pq"

	"github.com/google/uuid"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	return db
}

// seedFixture creates a fresh, isolated chain/account/asset/(optional route)
// set per test so tests can run concurrently without colliding, and returns
// the IDs needed to build entity.Transfer rows and call ProcessBlock.
type fixture struct {
	ChainID            string
	MonitoredAccountID string
	AssetID            string
	WalletID           string
}

func seedFixture(t *testing.T, db *sql.DB, withRoute bool, routeMemoType, routeMemo *string) fixture {
	t.Helper()
	suffix := uuid.NewString()[:8]

	var chainID string
	err := db.QueryRow(`
		INSERT INTO chains (name, chain_type, rpc_endpoint, confirmations_required, supports_memo)
		VALUES ($1, 'classic-ledger', 'https://example.invalid', 1, true)
		RETURNING id`, "test-chain-"+suffix).Scan(&chainID)
	if err != nil {
		t.Fatalf("seed chain: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO chain_sync_status (chain_id, last_processed_height) VALUES ($1, 0)`, chainID); err != nil {
		t.Fatalf("seed chain_sync_status: %v", err)
	}

	var acctID string
	err = db.QueryRow(`
		INSERT INTO monitored_accounts (chain_id, address) VALUES ($1, $2) RETURNING id`,
		chainID, "GACCOUNT"+suffix).Scan(&acctID)
	if err != nil {
		t.Fatalf("seed monitored_account: %v", err)
	}

	var assetID string
	err = db.QueryRow(`
		INSERT INTO assets (chain_id, symbol, decimals) VALUES ($1, 'XLM', 7) RETURNING id`,
		chainID).Scan(&assetID)
	if err != nil {
		t.Fatalf("seed asset: %v", err)
	}

	var walletID string
	err = db.QueryRow(`
		INSERT INTO users (email) VALUES ($1) RETURNING id`, fmt.Sprintf("user-%s@test.invalid", suffix)).Scan(&walletID)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	err = db.QueryRow(`
		INSERT INTO wallets (user_id) VALUES ($1) RETURNING id`, walletID).Scan(&walletID)
	if err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	if withRoute {
		_, err = db.Exec(`
			INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
			VALUES ($1, $2, $3, $4, $5)`,
			acctID, chainID, walletID, routeMemoType, routeMemo)
		if err != nil {
			t.Fatalf("seed deposit_route: %v", err)
		}
	}

	return fixture{ChainID: chainID, MonitoredAccountID: acctID, AssetID: assetID, WalletID: walletID}
}
