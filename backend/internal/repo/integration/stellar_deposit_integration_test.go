//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func webhookCount(t *testing.T, db *sql.DB, txHash string) (n int) {
	t.Helper()
	require.NoError(t, db.QueryRow(`
		SELECT count(*) FROM webhook_events e JOIN transactions t ON t.id = e.transaction_id
		WHERE t.tx_hash = $1 AND e.event_type = 'tx.confirmed'`, txHash).Scan(&n))
	return n
}

// Two customers share one Stellar account. A correct memo is attributed and
// announced exactly once; a missing or wrong memo is credited to nobody until
// staff route it, and only then announced.
func TestStellarDeposits_AttributedAndAnnounced(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	chain := chainName(t, db, cf.ChainID)

	_, err := pg.CreateDepositRoute(ctx, cf.WalletID, cf.UserID, "sandbox", chain)
	require.NoError(t, err)
	userB, walletB := seedSecondWalletUser(t, db)
	_, err = db.Exec(`INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ($1, 'https://b.test.invalid/hook', 'whsec_b')`, userB)
	require.NoError(t, err)
	routeB, err := pg.CreateDepositRoute(ctx, walletB, userB, "sandbox", chain)
	require.NoError(t, err)

	suffix := uuid.NewString()
	memoType, wrong, height, hash := "id", "999999", int64(10), "h10"
	deposit := func(name string, mt, m *string) entity.Transfer {
		return entity.Transfer{
			ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, AssetID: cf.AssetID,
			TxHash: name + suffix, From: "GFROM", To: "GTO", MemoType: mt, Memo: m, AmountRaw: "10000000",
			Status: "confirmed", Confirmations: 1, BlockHeight: &height, BlockHash: &hash,
		}
	}
	block := []entity.Transfer{
		deposit("good", &memoType, routeB.Memo), deposit("none", nil, nil), deposit("wrong", &memoType, &wrong),
	}
	ingest := usecase.NewIngest(pg, pg, testLogger())
	for range 2 { // the second pass is a crash replay
		require.NoError(t, ingest.ProcessBlock(ctx, cf.ChainID, height, hash, block))
	}
	require.NoError(t, usecase.NewConfirmationPoller(pg, pg, testLogger()).PollChain(ctx, cf.ChainID, 1))

	require.Equal(t, 1, webhookCount(t, db, "good"+suffix))
	for _, name := range []string{"none", "wrong"} {
		var route sql.NullString
		require.NoError(t, db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE tx_hash = $1`, name+suffix).Scan(&route))
		require.False(t, route.Valid, "%s-memo deposit must stay unrouted", name)
		require.Zero(t, webhookCount(t, db, name+suffix))
	}

	var transferID, adminID string
	require.NoError(t, db.QueryRow(`SELECT id FROM transactions WHERE tx_hash = $1`, "none"+suffix).Scan(&transferID))
	require.NoError(t, db.QueryRow(`INSERT INTO admin_users (email, display_name, role) VALUES ($1, 'Ops', 'ops') RETURNING id`, suffix+"@ops.invalid").Scan(&adminID))
	meta := usecase.AdminMutationMeta{AdminUserID: adminID}
	tx, err := pg.BeginAdminMutationTx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	caseID, err := tx.OpenReconciliationCase(ctx, meta, transferID)
	require.NoError(t, err)
	require.NoError(t, tx.ResolveReconciliationCaseByRouting(ctx, meta, caseID, routeB.ID))
	require.NoError(t, tx.Commit())
	require.Equal(t, 1, webhookCount(t, db, "none"+suffix))
}
