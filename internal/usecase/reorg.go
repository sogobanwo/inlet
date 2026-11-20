package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jes-labs/inlet/internal/adapters"
)

type BlockHeaderProvider interface {
	BlockHeader(ctx context.Context, height int64) (hash, parent string, err error)
}

type ReorgStore interface {
	ChainSyncCursor(ctx context.Context, chainID string) (syncStatus string, height int64, hash string, err error)
	BlockHeaderAtHeight(ctx context.Context, chainID string, height int64) (hash, parent string, err error)
	OrphanTransfersByBlockHash(ctx context.Context, chainID string, blockHash string) (int64, error)
	RewindCursor(ctx context.Context, chainID string, height int64, blockHash string) error
	TruncateBlockHeadersAbove(ctx context.Context, chainID string, height int64) error
	MarkPermanentlyExcludedFailed(ctx context.Context, chainID string, olderThanHeight int64) (int64, error)
}

type ReorgReconciler struct {
	store   ReorgStore
	headers BlockHeaderProvider
	log     *slog.Logger
}

func NewReorgReconciler(store ReorgStore, headers BlockHeaderProvider, log *slog.Logger) *ReorgReconciler {
	return &ReorgReconciler{store: store, headers: headers, log: log}
}

// Detect checks if the incoming block's parent matches the cursor's block hash.
// If height == lastHeight + 1 and lastBlockHash != "" and incomingParent != lastBlockHash, returns true.
func (r *ReorgReconciler) Detect(ctx context.Context, chainID string, blockHeight int64, blockParent string) (bool, error) {
	_, lastHeight, lastHash, err := r.store.ChainSyncCursor(ctx, chainID)
	if err != nil {
		return false, err
	}
	if lastHeight <= 0 || lastHash == "" {
		return false, nil
	}
	if blockHeight == lastHeight+1 && !strings.EqualFold(blockParent, lastHash) {
		return true, nil
	}
	return false, nil
}

// Reconcile performs §4.1 reorg handling:
// 1. Walk back comparing stored hashes to canonical hashes to find the fork point.
// 2. Mark abandoned block transfers as orphaned.
// 3. Rewind cursor to fork point.
// Returns forkPointHeight and list of abandoned block hashes.
func (r *ReorgReconciler) Reconcile(ctx context.Context, chainID string, incomingBlock adapters.Block) (int64, []string, error) {
	_, lastHeight, lastHash, err := r.store.ChainSyncCursor(ctx, chainID)
	if err != nil {
		return 0, nil, fmt.Errorf("read sync cursor: %w", err)
	}

	r.log.Warn("reorg detected: parent-hash mismatch",
		"chain_id", chainID,
		"incoming_height", incomingBlock.Height,
		"incoming_parent", incomingBlock.Parent,
		"stored_height", lastHeight,
		"stored_hash", lastHash)

	// Step 1: Walk back
	currHeight := incomingBlock.Height - 1
	currCanonicalHash := strings.ToLower(incomingBlock.Parent)
	var abandonedHashes []string
	var forkPointHeight int64 = 0
	var forkPointHash string

	for currHeight > 0 {
		storedHash, _, err := r.store.BlockHeaderAtHeight(ctx, chainID, currHeight)
		if err != nil {
			if currHeight == 1 {
				forkPointHeight = 0
				forkPointHash = ""
				break
			}
			return 0, nil, fmt.Errorf("walkback: lookup stored header at height %d: %w", currHeight, err)
		}

		storedHash = strings.ToLower(storedHash)
		if storedHash == currCanonicalHash {
			// Found fork point!
			forkPointHeight = currHeight
			forkPointHash = storedHash
			break
		}

		// Hash mismatch: stored block was on the abandoned fork
		abandonedHashes = append(abandonedHashes, storedHash)

		// Ask canonical provider for header at currHeight - 1
		if r.headers != nil && currHeight > 1 {
			canHash, _, err := r.headers.BlockHeader(ctx, currHeight-1)
			if err != nil {
				return 0, nil, fmt.Errorf("walkback: lookup canonical header at height %d: %w", currHeight-1, err)
			}
			currCanonicalHash = strings.ToLower(canHash)
		}
		currHeight--
	}

	// Step 2: Orphan transfers by block_hash
	for _, abandoned := range abandonedHashes {
		orphanedCount, err := r.store.OrphanTransfersByBlockHash(ctx, chainID, abandoned)
		if err != nil {
			return 0, nil, fmt.Errorf("orphan block %s: %w", abandoned, err)
		}
		r.log.Info("orphaned transfers for abandoned block",
			"chain_id", chainID, "block_hash", abandoned, "count", orphanedCount)
	}

	// Step 3: Rewind cursor to fork point
	if err := r.store.RewindCursor(ctx, chainID, forkPointHeight, forkPointHash); err != nil {
		return 0, nil, fmt.Errorf("rewind cursor to %d: %w", forkPointHeight, err)
	}

	// Truncate abandoned headers above fork point
	if err := r.store.TruncateBlockHeadersAbove(ctx, chainID, forkPointHeight); err != nil {
		return 0, nil, fmt.Errorf("truncate headers above %d: %w", forkPointHeight, err)
	}

	r.log.Info("reorg reconciliation complete",
		"chain_id", chainID,
		"fork_point", forkPointHeight,
		"abandoned_blocks", len(abandonedHashes))

	return forkPointHeight, abandonedHashes, nil
}

// MarkPermanentExclusion marks orphaned transfers older than finality window as failed.
func (r *ReorgReconciler) MarkPermanentExclusion(ctx context.Context, chainID string, currentTip int64, finalityDepth int) (int64, error) {
	if finalityDepth <= 0 {
		finalityDepth = 12
	}
	threshold := currentTip - int64(finalityDepth)
	if threshold <= 0 {
		return 0, nil
	}
	return r.store.MarkPermanentlyExcludedFailed(ctx, chainID, threshold)
}
