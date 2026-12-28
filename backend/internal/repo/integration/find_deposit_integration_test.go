//go:build integration

package repo_test

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

type fakeChain struct {
	block    adapters.Block
	closedAt time.Time
}

func (f fakeChain) FindTransaction(context.Context, string) (adapters.Block, time.Time, error) {
	return f.block, f.closedAt, nil
}
func (fakeChain) FinalityDepth() int { return 1 }

// testChain points the finder, which always asks for Stellar, at the test's
// own chain so the suite never touches the seeded one.
type testChain struct {
	*repo.Postgres
	name string
}

func (c testChain) ChainByName(ctx context.Context, _ string) (string, int, error) {
	return c.Postgres.ChainByName(ctx, c.name)
}

func TestDepositFinder(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	name := chainName(t, db, cf.ChainID)
	userB, walletB := seedSecondWalletUser(t, db)
	_, err := db.Exec(`INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ($1, 'https://b.test.invalid/hook', 'whsec_b')`, userB)
	require.NoError(t, err)
	route, err := pg.CreateDepositRoute(ctx, walletB, userB, "sandbox", name)
	require.NoError(t, err)
	var created time.Time
	require.NoError(t, db.QueryRow(`SELECT created_at FROM deposit_routes WHERE id = $1`, route.ID).Scan(&created))
	cursor := func() (height int64) {
		require.NoError(t, db.QueryRow(`SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1`, cf.ChainID).Scan(&height))
		return height
	}
	before := cursor()

	send := func(to string, sentAt time.Time) (string, *usecase.DepositFinder) {
		hash := uuid.NewString()
		block := adapters.Block{Height: 5, Hash: "h5", Transfers: []adapters.Transfer{{
			TxHash: hash, From: "GFROM", To: to, Asset: adapters.AssetRef{Symbol: "XLM"},
			AmountRaw: big.NewInt(25000000), MemoType: route.MemoType, Memo: route.Memo,
		}}}
		return hash, usecase.NewDepositFinder(fakeChain{block, sentAt}, testChain{pg, name}, pg, testLogger())
	}

	t.Run("missed deposit is credited and announced once", func(t *testing.T) {
		hash, finder := send(route.Address, created.Add(time.Minute))
		var id string
		for range 2 {
			found, err := finder.Find(ctx, userB, "sandbox", hash)
			require.NoError(t, err)
			require.Equal(t, usecase.DepositCredited, found.Status)
			require.Len(t, found.Transfers, 1)
			require.Equal(t, "confirmed", found.Transfers[0].Status)
			if id != "" {
				require.Equal(t, id, found.Transfers[0].ID)
			}
			id = found.Transfers[0].ID
		}
		require.Equal(t, 1, webhookCount(t, db, hash))

		_, err := finder.Find(ctx, cf.UserID, "sandbox", hash)
		require.ErrorIs(t, err, usecase.ErrDepositNotFound, "another customer must not learn whose it is")
		_, err = finder.Find(ctx, userB, "production", hash)
		require.ErrorIs(t, err, usecase.ErrDepositNotFound)
	})

	t.Run("payment older than its matching route is left for staff", func(t *testing.T) {
		hash, finder := send(route.Address, created.Add(-time.Minute))
		found, err := finder.Find(ctx, userB, "sandbox", hash)
		require.NoError(t, err)
		require.Equal(t, usecase.DepositUnrouted, found.Status)
		require.Empty(t, found.Transfers)
		require.Zero(t, webhookCount(t, db, hash))
		var queued int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM admin_v_reconciliation_queue WHERE tx_hash = $1`, hash).Scan(&queued))
		require.Equal(t, 1, queued)
	})

	t.Run("unwatched address records nothing", func(t *testing.T) {
		hash, finder := send("GSOMEONEELSE", created.Add(time.Minute))
		_, err := finder.Find(ctx, userB, "sandbox", hash)
		require.ErrorIs(t, err, usecase.ErrDepositNotFound)
		var n int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM transactions WHERE tx_hash = $1`, hash).Scan(&n))
		require.Zero(t, n)
	})

	require.Equal(t, before, cursor(), "the ingester's cursor must not move")
}
