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

// ResolveRoute — unchanged, still the reference/contract-test implementation.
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

// ProcessBlock implements IMPLEMENTATION.md §4 / ING-4: resolve a route and
// insert each transfer, then advance the cursor — all in ONE DB transaction
// (FR-ING-9). The cursor advances even when transfers is empty (most blocks
// on most chains carry no monitored activity, but sync must still progress).
//
// Crash-safety: any error here — including a mid-loop crash via kill -9 —
// leaves the transaction uncommitted, so Postgres rolls it back and the
// cursor stays at its last committed value. The next call reprocesses the
// same block; InsertTransfer's ON CONFLICT DO NOTHING makes every re-insert
// a no-op, so replay produces zero duplicates.
func (in *Ingest) ProcessBlock(ctx context.Context, chainID string, blockHeight int64, blockHash string, transfers []entity.Transfer) error {
	btx, err := in.txs.BeginBlockTx(ctx)
	if err != nil {
		return fmt.Errorf("begin block tx (chain %s height %d): %w", chainID, blockHeight, err)
	}
	// If we return before Commit, this rolls back. Rollback after a
	// successful Commit returns sql.ErrTxDone, which we discard — it's not
	// an error in this position, just Go's DB/SQL package telling us the
	// transaction is already finished.
	defer func() { _ = btx.Rollback() }()

	for _, t := range transfers {
		routeID, err := btx.ResolveRoute(ctx, t.MonitoredAccountID, t.MemoType, t.Memo)
		if err != nil {
			return fmt.Errorf("resolve route for %s#%d: %w", t.TxHash, t.EventIndex, err)
		}
		// routeID == nil here is the expected "unrouted" outcome (FR-ING-2)
		// — the transfer is still recorded, just lands in the
		// reconciliation queue via a NULL deposit_route_id.
		t.DepositRouteID = routeID
		if t.Status == "" {
			t.Status = "pending"
		}

		if _, err := btx.InsertTransfer(ctx, t); err != nil {
			return fmt.Errorf("insert transfer %s#%d: %w", t.TxHash, t.EventIndex, err)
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
