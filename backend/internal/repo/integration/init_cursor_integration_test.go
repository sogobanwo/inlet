//go:build integration

package repo_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/repo"
)

// A restart must never move a cursor that has progress, or deposits are skipped.
func TestInitCursor_OnlyMovesAnUnusedChain(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	for _, tc := range []struct {
		height int64
		moved  bool
	}{{499, true}, {9000, false}} {
		moved, err := pg.InitCursor(context.Background(), fx.ChainID, tc.height)
		require.NoError(t, err)
		require.Equal(t, tc.moved, moved)

		var height int64
		require.NoError(t, db.QueryRow(`SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1`, fx.ChainID).Scan(&height))
		require.Equal(t, int64(499), height)
	}
}
