package usecase

import (
	"context"
	"fmt"
	"log/slog"
)

// Anchorer handles submitting Merkle roots to the anchor chain (e.g. Stellar MEMO_HASH)
// and enqueuing batch.settled webhooks upon confirmation (IMPLEMENTATION.md §7, MRK-3).
type Anchorer struct {
	txBeginner    MerkleBatchTxBeginner
	chainProvider AnchorChainClient
	log           *slog.Logger
	anchorChainID string
}

// AnchorChainClient is the client capable of anchoring a Merkle root on-chain.
type AnchorChainClient interface {
	// AnchorRoot submits the 32-byte hex root to the anchor chain (e.g. as Stellar MEMO_HASH)
	// and returns the transaction hash.
	AnchorRoot(ctx context.Context, merkleRootHex string) (txHash string, err error)
}

// NewAnchorer creates an Anchorer.
func NewAnchorer(tb MerkleBatchTxBeginner, client AnchorChainClient, anchorChainID string, l *slog.Logger) *Anchorer {
	return &Anchorer{
		txBeginner:    tb,
		chainProvider: client,
		log:           l,
		anchorChainID: anchorChainID,
	}
}

// AnchorBatch anchors a closed batch by submitting its root to the anchor chain,
// transitions the batch status to 'anchored', and enqueues batch.settled webhooks.
func (a *Anchorer) AnchorBatch(ctx context.Context, batchID string, merkleRoot string) (string, error) {
	if a.chainProvider == nil {
		return "", fmt.Errorf("anchor chain provider not configured")
	}

	txHash, err := a.chainProvider.AnchorRoot(ctx, merkleRoot)
	if err != nil {
		return "", fmt.Errorf("submit anchor transaction: %w", err)
	}

	tx, err := a.txBeginner.BeginMerkleBatchTx(ctx)
	if err != nil {
		return "", fmt.Errorf("begin merkle batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.AnchorBatch(ctx, batchID, a.anchorChainID, txHash); err != nil {
		return "", fmt.Errorf("anchor batch in db: %w", err)
	}

	if err := tx.EnqueueBatchSettledWebhooks(ctx, batchID); err != nil {
		return "", fmt.Errorf("enqueue batch.settled webhooks: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit anchor transaction: %w", err)
	}

	a.log.Info("anchored merkle batch and enqueued batch.settled webhooks",
		"batch_id", batchID, "anchor_chain_id", a.anchorChainID, "anchor_tx_hash", txHash)

	return txHash, nil
}
