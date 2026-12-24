package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Anchorer publishes closed batches' Merkle roots on the anchor chain and
// enqueues batch.settled webhooks once they are there (IMPLEMENTATION.md §7,
// MRK-3).
type Anchorer struct {
	txBeginner    MerkleBatchTxBeginner
	chainProvider AnchorChainClient
	log           *slog.Logger
	anchorChainID string
}

// AnchorReceipt says where a root was published.
type AnchorReceipt struct {
	TxHash     string
	ContractID string
}

// AnchorChainClient publishes a Merkle root and returns once it is final.
// Publishing the same root twice must be harmless: if the process dies after
// publishing but before recording it, the batch is published again.
type AnchorChainClient interface {
	AnchorRoot(ctx context.Context, merkleRootHex string, txCount int) (AnchorReceipt, error)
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

// AnchorPending anchors every closed batch, including any left over from an
// earlier failure. One failing batch does not hold up the others.
func (a *Anchorer) AnchorPending(ctx context.Context, batches ClosedBatchReader) error {
	pending, err := batches.ClosedBatches(ctx)
	if err != nil {
		return fmt.Errorf("list closed batches: %w", err)
	}
	var errs []error
	for _, b := range pending {
		if _, err := a.AnchorBatch(ctx, b); err != nil {
			errs = append(errs, fmt.Errorf("batch %s: %w", b.ID, err))
		}
	}
	return errors.Join(errs...)
}

// AnchorBatch publishes a closed batch's root, marks the batch 'anchored', and
// enqueues its batch.settled webhooks.
func (a *Anchorer) AnchorBatch(ctx context.Context, batch ClosedBatch) (AnchorReceipt, error) {
	receipt, err := a.chainProvider.AnchorRoot(ctx, batch.Root, batch.TxCount)
	if err != nil {
		return AnchorReceipt{}, fmt.Errorf("submit anchor transaction: %w", err)
	}

	tx, err := a.txBeginner.BeginMerkleBatchTx(ctx)
	if err != nil {
		return AnchorReceipt{}, fmt.Errorf("begin merkle batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.AnchorBatch(ctx, batch.ID, a.anchorChainID, receipt); err != nil {
		return AnchorReceipt{}, fmt.Errorf("anchor batch in db: %w", err)
	}

	if err := tx.EnqueueBatchSettledWebhooks(ctx, batch.ID); err != nil {
		return AnchorReceipt{}, fmt.Errorf("enqueue batch.settled webhooks: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AnchorReceipt{}, fmt.Errorf("commit anchor transaction: %w", err)
	}

	a.log.Info("anchored merkle batch",
		"batch_id", batch.ID, "root", batch.Root, "tx_count", batch.TxCount,
		"anchor_tx_hash", receipt.TxHash, "contract", receipt.ContractID)
	return receipt, nil
}
