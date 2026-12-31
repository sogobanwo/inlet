//go:build integration

package repo_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/merkle"
)

type fakeRegistry struct {
	fail  bool
	calls map[string]int
}

func (f *fakeRegistry) AnchorRoot(_ context.Context, root string, txCount int) (usecase.AnchorReceipt, error) {
	if f.fail {
		return usecase.AnchorReceipt{}, errors.New("rpc down")
	}
	f.calls[root] = txCount
	return usecase.AnchorReceipt{TxHash: "anchor-tx", ContractID: "CCONTRACT"}, nil
}

// A deposit goes from confirmed to provable: batched, anchored even though the
// first attempt fails, announced once, and served with a proof that verifies.
func TestAnchorPending_RecordsAnchorAndNotifies(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	pg := repo.NewPostgres(db)
	cf := seedConfirmationFixture(t, db, 1)
	route, err := pg.CreateDepositRoute(ctx, cf.WalletID, cf.UserID, "sandbox", chainName(t, db, cf.ChainID))
	require.NoError(t, err)

	hash, height := "anchor-"+uuid.NewString(), int64(5)
	require.NoError(t, usecase.NewIngest(pg, pg, testLogger()).ProcessBlock(ctx, cf.ChainID, height, "h5", []entity.Transfer{{
		ChainID: cf.ChainID, MonitoredAccountID: cf.MonitoredAccountID, AssetID: cf.AssetID,
		TxHash: hash, From: "GFROM", To: "GTO", MemoType: route.MemoType, Memo: route.Memo,
		AmountRaw: "10000000", Status: "confirmed", Confirmations: 1, BlockHeight: &height,
	}}))
	var id string
	require.NoError(t, db.QueryRow(`SELECT id FROM transactions WHERE tx_hash = $1`, hash).Scan(&id))

	batcher := usecase.NewMerkleBatcher(pg, pg, testLogger(), 10000)
	_, err = batcher.IngestCandidates(ctx)
	require.NoError(t, err)
	batchID, root, count, err := batcher.CloseOpenBatch(ctx)
	require.NoError(t, err)

	registry := &fakeRegistry{fail: true, calls: map[string]int{}}
	anchorer := usecase.NewAnchorer(pg, registry, cf.ChainID, testLogger())
	require.Error(t, anchorer.AnchorPending(ctx, pg))
	proof, err := pg.GetTransferProof(ctx, id, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Nil(t, proof.AnchorTxHash, "a failed attempt must not look anchored")

	registry.fail = false
	require.NoError(t, anchorer.AnchorPending(ctx, pg))
	require.NoError(t, anchorer.AnchorPending(ctx, pg)) // nothing left to do
	require.Equal(t, count, registry.calls[root])

	proof, err = pg.GetTransferProof(ctx, id, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Equal(t, "anchor-tx", *proof.AnchorTxHash)
	require.Equal(t, "CCONTRACT", *proof.AnchorContract)
	require.Equal(t, cf.WalletID, *proof.CustomerID)
	path := make([]merkle.ProofPathEntry, len(proof.ProofPath))
	for i, p := range proof.ProofPath {
		path[i] = merkle.ProofPathEntry{Hash: p.Hash, Position: p.Position}
	}
	ok, err := merkle.VerifyTransferProof(merkle.LeafFields{
		Chain: chainName(t, db, cf.ChainID), TxHash: hash, FromAddress: "GFROM", ToAddress: "GTO",
		AmountRaw: "10000000", AssetID: cf.AssetID, CustomerID: cf.WalletID, Salt: *proof.Salt,
	}, path, proof.MerkleRoot)
	require.NoError(t, err)
	require.True(t, ok)

	// Other tests' deposits can land in the same batch, so look at this customer's events only.
	rows, err := db.Query(`SELECT e.payload FROM webhook_events e JOIN webhook_endpoints w ON w.id = e.webhook_endpoint_id
		WHERE e.merkle_batch_id = $1 AND e.event_type = 'batch.settled' AND w.user_id = $2`, batchID, cf.UserID)
	require.NoError(t, err)
	defer rows.Close()
	var payloads [][]byte
	for rows.Next() {
		var p []byte
		require.NoError(t, rows.Scan(&p))
		payloads = append(payloads, p)
	}
	require.Len(t, payloads, 1)
	var event struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(payloads[0], &event))
	require.Equal(t, root, event.Data["merkle_root"])
	require.Equal(t, "CCONTRACT", event.Data["anchor_contract"])
	require.NotEmpty(t, event.Data["anchored_at"])

	// The list endpoints show it to its owner and to nobody else.
	batches, err := pg.ListProofBatches(ctx, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Len(t, batches, 1)
	require.Equal(t, []string{id}, batches[0].TransferIDs)
	require.Equal(t, "anchored", batches[0].Status)
	events, err := pg.ListWebhookEvents(ctx, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Len(t, events, 2) // tx.confirmed and batch.settled
	wallets, err := pg.ListWallets(ctx, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Len(t, wallets, 1)
	require.Equal(t, route.Memo, wallets[0].DepositRoutes[0].Memo)
	endpoints, err := pg.ListWebhookEndpoints(ctx, cf.UserID, "sandbox")
	require.NoError(t, err)
	require.Len(t, endpoints, 1)

	stranger, _ := seedSecondWalletUser(t, db)
	for _, who := range []struct{ user, env string }{{stranger, "sandbox"}, {cf.UserID, "production"}} {
		b, err := pg.ListProofBatches(ctx, who.user, who.env)
		require.NoError(t, err)
		require.Empty(t, b)
		e, err := pg.ListWebhookEvents(ctx, who.user, who.env)
		require.NoError(t, err)
		require.Empty(t, e)
		ep, err := pg.ListWebhookEndpoints(ctx, who.user, who.env)
		require.NoError(t, err)
		require.Empty(t, ep)
	}
	theirs, err := pg.ListWallets(ctx, cf.UserID, "production")
	require.NoError(t, err)
	require.Empty(t, theirs)
}
