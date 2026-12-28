//go:build integration

package repo_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// A proof names the customer, so a deposit held for review must wait for one.
func TestProofs_HeldDepositWaitsUntilCredited(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	route, err := pg.CreateDepositRoute(ctx, cf.WalletID, cf.UserID, "sandbox", chainName(t, db, cf.ChainID))
	require.NoError(t, err)

	var id string
	require.NoError(t, db.QueryRow(`
		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
			from_address, to_address, amount_raw, status, block_height, confirmations)
		VALUES ($1, $2, $3, $4, 0, 'GFROM', 'GTO', '5', 'confirmed', 5, 1) RETURNING id`,
		cf.ChainID, cf.MonitoredAccountID, cf.AssetID, "held-"+uuid.NewString()).Scan(&id))

	batcher := usecase.NewMerkleBatcher(pg, pg, testLogger(), 10000)
	batched := func() bool {
		_, err := batcher.IngestCandidates(ctx)
		require.NoError(t, err)
		var in bool
		require.NoError(t, db.QueryRow(`SELECT merkle_batch_id IS NOT NULL FROM transactions WHERE id = $1`, id).Scan(&in))
		return in
	}
	require.False(t, batched(), "nobody has been credited yet")

	_, err = db.Exec(`UPDATE transactions SET deposit_route_id = $2 WHERE id = $1`, id, route.ID)
	require.NoError(t, err)
	require.True(t, batched())
	_, _, _, err = batcher.CloseOpenBatch(ctx)
	require.NoError(t, err)
	proof, err := pg.GetTransferProof(ctx, id, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Equal(t, cf.WalletID, *proof.CustomerID)
}

// Before migration 20 a held deposit could already be in the open batch.
func TestMigration20_ReleasesHeldDeposits(t *testing.T) {
	db := openTestDB(t)
	cf := seedConfirmationFixture(t, db, 1)
	sqlText, err := os.ReadFile("../../../migrations/000020_proof_customer.sql")
	require.NoError(t, err)
	up, down, ok := strings.Cut(string(sqlText), "-- migrate:down")
	require.True(t, ok)

	tx, err := db.Begin()
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(down)
	require.NoError(t, err)
	var batch, id string
	require.NoError(t, tx.QueryRow(`INSERT INTO merkle_batches (status, tx_count) VALUES ('open', 3) RETURNING id`).Scan(&batch))
	require.NoError(t, tx.QueryRow(`
		INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
			from_address, to_address, amount_raw, status, block_height, confirmations, merkle_batch_id)
		VALUES ($1, $2, $3, $4, 0, 'GFROM', 'GTO', '5', 'confirmed', 5, 1, $5) RETURNING id`,
		cf.ChainID, cf.MonitoredAccountID, cf.AssetID, "old-"+uuid.NewString(), batch).Scan(&id))

	_, err = tx.Exec(up)
	require.NoError(t, err)
	var released bool
	require.NoError(t, tx.QueryRow(`SELECT merkle_batch_id IS NULL FROM transactions WHERE id = $1`, id).Scan(&released))
	require.True(t, released)
	var count int
	require.NoError(t, tx.QueryRow(`SELECT tx_count FROM merkle_batches WHERE id = $1`, batch).Scan(&count))
	require.Equal(t, 2, count)
}
