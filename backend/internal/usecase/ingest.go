package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jes-labs/inlet/internal/entity"
)

type Ingest struct {
	routes RouteReader
	txs    BlockTxBeginner
	log    *slog.Logger
}

func NewIngest(routes RouteReader, txs BlockTxBeginner, log *slog.Logger) *Ingest {
	return &Ingest{routes: routes, txs: txs, log: log}
}

// ResolveRoute  unchanged, still the reference/contract-test implementation.
func (in *Ingest) ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	routes, err := in.routes.RoutesForAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if memoType != nil && memo != nil {
		for _, r := range routes {
			if !r.Active || r.MemoType == nil || r.Memo == nil {
				continue
			}
			if *r.MemoType == *memoType && *r.Memo == *memo {
				id := r.ID
				return &id, nil
			}
		}
	}
	for _, r := range routes {
		if r.Active && r.Memo == nil && r.MemoType == nil {
			id := r.ID
			return &id, nil
		}
	}
	return nil, nil
}

// BlockHeaderRecorder is an optional extension for BlockTx to persist headers for reorg walkback.
type BlockHeaderRecorder interface {
	RecordBlockHeader(ctx context.Context, chainID string, height int64, blockHash, parentHash string) error
}

// ProcessBlock implements IMPLEMENTATION.md §4 / ING-4: resolve a route and
// insert each transfer, then advance the cursor  all in ONE DB transaction
// (FR-ING-9). The cursor advances even when transfers is empty (most blocks
// on most chains carry no monitored activity, but sync must still progress).
func (in *Ingest) ProcessBlock(ctx context.Context, chainID string, blockHeight int64, blockHash string, transfers []entity.Transfer) error {
	return in.ProcessBlockWithParent(ctx, chainID, blockHeight, blockHash, "", transfers)
}

// ProcessBlockWithParent persists transfers, records block headers if parentHash is non-empty,
// and advances the cursor atomically.
func (in *Ingest) ProcessBlockWithParent(ctx context.Context, chainID string, blockHeight int64, blockHash, parentHash string, transfers []entity.Transfer) error {
	btx, err := in.txs.BeginBlockTx(ctx)
	if err != nil {
		return fmt.Errorf("begin block tx (chain %s height %d): %w", chainID, blockHeight, err)
	}
	defer func() { _ = btx.Rollback() }()

	for _, t := range transfers {
		if t.ConflictingCustomer() {
			in.log.Warn("deposit names two customers, left for staff", "tx_hash", t.TxHash, "event_index", t.EventIndex)
		} else {
			routeID, err := btx.ResolveRoute(ctx, t.MonitoredAccountID, t.MemoType, t.Memo)
			if err != nil {
				return fmt.Errorf("resolve route for %s#%d: %w", t.TxHash, t.EventIndex, err)
			}
			t.DepositRouteID = routeID
		}
		if t.Status == "" {
			t.Status = "pending"
		}

		if _, err := btx.InsertTransfer(ctx, t); err != nil {
			return fmt.Errorf("insert transfer %s#%d: %w", t.TxHash, t.EventIndex, err)
		}
	}

	if parentHash != "" {
		if rec, ok := btx.(BlockHeaderRecorder); ok {
			if err := rec.RecordBlockHeader(ctx, chainID, blockHeight, blockHash, parentHash); err != nil {
				return fmt.Errorf("record block header %d: %w", blockHeight, err)
			}
		}
	}

	if err := btx.AdvanceCursor(ctx, chainID, blockHeight, blockHash); err != nil {
		return fmt.Errorf("advance cursor to height %d: %w", blockHeight, err)
	}

	if err := btx.Commit(); err != nil {
		return fmt.Errorf("commit block %d: %w", blockHeight, err)
	}
	return nil
}
