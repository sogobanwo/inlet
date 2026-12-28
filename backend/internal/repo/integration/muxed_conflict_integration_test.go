//go:build integration

package repo_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"math/big"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// An M-address for one customer and a memo for another: whichever way it
// arrives, nobody is credited or told, and staff see both.
func TestMuxedConflict_WaitsForStaff(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	name := chainName(t, db, cf.ChainID)
	route, err := pg.CreateDepositRoute(ctx, cf.WalletID, cf.UserID, "sandbox", name)
	require.NoError(t, err)

	block := func(muxedID string) (string, adapters.Block) {
		hash := "muxed-" + uuid.NewString()
		return hash, adapters.Block{Height: 5, Hash: "h5", Transfers: []adapters.Transfer{{
			TxHash: hash, From: "GFROM", To: route.Address, Asset: adapters.AssetRef{Symbol: "XLM"},
			AmountRaw: big.NewInt(5), MemoType: route.MemoType, Memo: route.Memo, MuxedID: &muxedID,
		}}}
	}
	live := func(b adapters.Block) {
		transfers, _, err := usecase.NewTransferMapper(pg, pg, cf.ChainID, 1, 1, 7).MapBlock(ctx, b)
		require.NoError(t, err)
		require.NoError(t, usecase.NewIngest(pg, pg, testLogger()).ProcessBlock(ctx, cf.ChainID, b.Height, b.Hash, transfers))
	}
	finder := func(b adapters.Block) {
		_, err := usecase.NewDepositFinder(fakeChain{b, time.Now().Add(time.Hour)}, testChain{pg, name}, pg, testLogger()).
			Find(ctx, cf.UserID, "sandbox", b.Transfers[0].TxHash)
		require.NoError(t, err)
	}

	for path, record := range map[string]func(adapters.Block){"live stream": live, "deposit finder": finder} {
		t.Run(path, func(t *testing.T) {
			hash, b := block("999999999")
			record(b)
			require.Zero(t, webhookCount(t, db, hash))
			items, err := pg.ListReconciliationQueue(ctx)
			require.NoError(t, err)
			found := false
			for _, it := range items {
				if it.TxHash == hash {
					found = true
					require.Equal(t, *route.Memo, *it.Memo)
					require.Equal(t, "999999999", *it.MuxedID)
				}
			}
			require.True(t, found, "staff must see it")

			hash, b = block(*route.Memo)
			record(b)
			var credited string
			require.NoError(t, db.QueryRow(`SELECT deposit_route_id FROM transactions WHERE tx_hash = $1`, hash).Scan(&credited))
			require.Equal(t, route.ID, credited, "an M-address and memo that agree are credited")
			require.Equal(t, 1, webhookCount(t, db, hash))
		})
	}
}
