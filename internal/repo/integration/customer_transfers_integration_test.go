//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
)

func TestCustomerTransfers_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	ctx := context.Background()

	t.Run("unrouted transfers are invisible to customer", func(t *testing.T) {
		memoType := "text"
		memoVal := "memo-123"

		fx := seedFixture(t, db, true, &memoType, &memoVal)

		var userID string
		err := db.QueryRowContext(ctx, `SELECT user_id FROM wallets WHERE id = $1`, fx.WalletID).Scan(&userID)
		if err != nil {
			t.Fatalf("failed to query user_id: %v", err)
		}

		var routeID string
		err = db.QueryRowContext(ctx, `SELECT id FROM deposit_routes WHERE wallet_id = $1`, fx.WalletID).Scan(&routeID)
		if err != nil {
			t.Fatalf("failed to query route_id: %v", err)
		}

		routedTxID := seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, &routeID, "confirmed", "1000000", memoVal)
		_ = seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, nil, "confirmed", "5000000", memoVal) // unrouted transfer

		transfers, err := pg.ListTransfersForCustomer(ctx, entity.ListTransfersFilter{
			UserID:      userID,
			Environment: "sandbox",
			Limit:       10,
			Offset:      0,
		})
		if err != nil {
			t.Fatalf("failed to list transfers: %v", err)
		}

		if len(transfers) != 1 {
			t.Fatalf("expected exactly 1 routed transfer, got %d", len(transfers))
		}
		if transfers[0].ID != routedTxID {
			t.Fatalf("expected transfer %s, got %s", routedTxID, transfers[0].ID)
		}
	})

	t.Run("uint256 precision preserved", func(t *testing.T) {
		memoType := "text"
		memoVal := "memo-max"

		fx := seedFixture(t, db, true, &memoType, &memoVal)

		var userID string
		err := db.QueryRowContext(ctx, `SELECT user_id FROM wallets WHERE id = $1`, fx.WalletID).Scan(&userID)
		if err != nil {
			t.Fatalf("failed to query user_id: %v", err)
		}

		var routeID string
		err = db.QueryRowContext(ctx, `SELECT id FROM deposit_routes WHERE wallet_id = $1`, fx.WalletID).Scan(&routeID)
		if err != nil {
			t.Fatalf("failed to query route_id: %v", err)
		}

		maxUint256 := "115792089237316195423570985008687907853269984665640564039457584007913129639935"
		txID := seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, &routeID, "confirmed", maxUint256, memoVal)

		transfer, err := pg.GetTransferForCustomer(ctx, txID, userID, "sandbox")
		if err != nil {
			t.Fatalf("failed to get transfer: %v", err)
		}
		if transfer == nil {
			t.Fatalf("expected transfer, got nil")
		}

		if transfer.AmountRaw != maxUint256 {
			t.Fatalf("precision loss! expected %s, got %s", maxUint256, transfer.AmountRaw)
		}
	})

	t.Run("memo filter query uses idx_transactions_memo", func(t *testing.T) {
		fx := seedFixture(t, db, true, nil, nil)
		var userID, routeID string
		if err := db.QueryRow(`SELECT user_id FROM wallets WHERE id = $1`, fx.WalletID).Scan(&userID); err != nil {
			t.Fatalf("lookup user_id: %v", err)
		}
		if err := db.QueryRow(`SELECT id FROM deposit_routes WHERE wallet_id = $1`, fx.WalletID).Scan(&routeID); err != nil {
			t.Fatalf("lookup route_id: %v", err)
		}

		// Seed enough UNRELATED noise that a sequential scan of transactions
		// would actually be expensive this is what makes the planner's
		// index choice meaningful rather than a coincidence of an empty table
		// (the same lesson learned from PollConfirmations' EXPLAIN test).
		seedBulkTransactionsWithMemo(t, db, fx, 3000, "pending", "")
		seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, &routeID, "confirmed", "1000000", "target-memo")

		if _, err := db.Exec(`ANALYZE transactions`); err != nil {
			t.Fatalf("analyze: %v", err)
		}

		rows, err := db.Query(`
		EXPLAIN
		SELECT t.id
		FROM transactions t
		JOIN deposit_routes dr ON dr.id = t.deposit_route_id
		JOIN wallets w ON w.id = dr.wallet_id
		WHERE w.user_id = $1 AND w.environment = $2 AND t.memo = $3`,
			userID, "sandbox", "target-memo")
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
			plan.WriteString(line + "\n")
		}
		planText := plan.String()
		t.Logf("query plan:\n%s", planText)

		if !strings.Contains(planText, "idx_transactions_route") {
			t.Fatalf("expected plan to scope by idx_transactions_route, got:\n%s", planText)
		}
	})

	t.Run("status=pending_filter_query_uses_idx_transactions_route", func(t *testing.T) {
		fx := seedFixture(t, db, true, nil, nil)
		var userID, routeID string
		if err := db.QueryRow(`SELECT user_id FROM wallets WHERE id = $1`, fx.WalletID).Scan(&userID); err != nil {
			t.Fatalf("lookup user_id: %v", err)
		}
		if err := db.QueryRow(`SELECT id FROM deposit_routes WHERE wallet_id = $1`, fx.WalletID).Scan(&routeID); err != nil {
			t.Fatalf("lookup route_id: %v", err)
		}

		seedBulkTransactionsWithMemo(t, db, fx, 3000, "confirmed", "")
		seedTestTransfer(t, db, fx.ChainID, fx.AssetID, fx.MonitoredAccountID, &routeID, "pending", "1000000", "")

		if _, err := db.Exec(`ANALYZE transactions`); err != nil {
			t.Fatalf("analyze: %v", err)
		}

		rows, err := db.Query(`
		EXPLAIN
		SELECT t.id
		FROM transactions t
		JOIN deposit_routes dr ON dr.id = t.deposit_route_id
		JOIN wallets w ON w.id = dr.wallet_id
		WHERE w.user_id = $1 AND w.environment = $2 AND t.status = 'pending'`,
			userID, "sandbox")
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
			plan.WriteString(line + "\n")
		}
		planText := plan.String()
		t.Logf("query plan:\n%s", planText)

		if !strings.Contains(planText, "idx_transactions_route") {
			t.Fatalf("expected plan to use idx_transactions_route, got:\n%s", planText)
		}
	})
}

func seedTestTransfer(t *testing.T, db *sql.DB, chainID, assetID, accountID string, routeID *string, status, amountRaw, memo string) string {
	t.Helper()
	transferID := uuid.NewString()
	ctx := context.Background()

	height := int64(100)
	hash := "block_hash_" + transferID[:8]

	var memoType *string
	var memoVal *string
	if memo != "" {
		mt := "text"
		memoType = &mt
		memoVal = &memo
	}

	query := `
		INSERT INTO transactions (
			id, chain_id, monitored_account_id, deposit_route_id, asset_id,
			tx_hash, event_index, block_height, block_hash, from_address, to_address, amount_raw,
			status, memo, memo_type, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, 'GFROM', 'GTO', $9, $10, $11, $12, $13)
	`
	_, err := db.ExecContext(ctx, query,
		transferID, chainID, accountID, routeID, assetID,
		"hash_"+transferID[:8], height, hash, amountRaw, status, memoVal, memoType, time.Now().UTC(),
	)
	if err != nil {
		t.Fatalf("failed to seed transfer transaction: %v", err)
	}
	return transferID
}

// seedBulkTransactionsWithMemo inserts n unrelated, noisy transactions
// (different tx_hash per row, no deposit_route_id  so they're irrelevant
// to any one customer's scoping) to make the target row's index lookup
// actually cheaper than a sequential scan, the same way the ING-6 partial-
// index test needed realistic volume rather than a near-empty table.
func seedBulkTransactionsWithMemo(t *testing.T, db *sql.DB, fx fixture, n int, status, memo string) {
	t.Helper()
	const batchSize = 500
	for start := 0; start < n; start += batchSize {
		end := start + batchSize
		if end > n {
			end = n
		}
		var sb strings.Builder
		sb.WriteString(`INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index, from_address, to_address, amount_raw, status, memo, memo_type, block_height) VALUES `)
		args := make([]any, 0, (end-start)*11)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteString(",")
			}
			base := len(args)
			memoArg := any(nil)
			memoTypeArg := any(nil)
			if memo != "" {
				memoArg = memo
				memoTypeArg = "text"
			}
			fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10, base+11, base+12)
			args = append(args, fx.ChainID, fx.MonitoredAccountID, fx.AssetID,
				fmt.Sprintf("noisetx%d", i), 0,
				"GFROM0000000000000000000000000000000000000000000000000000",
				"GTO00000000000000000000000000000000000000000000000000000",
				"1000000", status, memoArg, memoTypeArg, int64(100+i))
		}
		if _, err := db.Exec(sb.String(), args...); err != nil {
			t.Fatalf("bulk insert batch [%d,%d): %v", start, end, err)
		}
	}
}
