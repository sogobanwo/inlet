package usecase

import (
	"context"
	"log/slog"

	"github.com/jes-labs/wsp/internal/entity"
)

// Ingest owns route resolution and (eventually) the per-block processing loop.
type Ingest struct {
	routes RouteReader
	log    *slog.Logger
}

func NewIngest(routes RouteReader, log *slog.Logger) *Ingest {
	return &Ingest{routes: routes, log: log}
}

// ResolveRoute implements FR-ING-3 precedence:
//
//	exact (memo_type, memo) match  >  whole-account route  >  nil (unrouted).
//
// Matching is byte-exact and never case-folded (FR-RTE-4): memo bytes are the
// identity on-chain. A nil return is NOT an error — the transfer must still be
// recorded (FR-ING-2) and will appear in the reconciliation queue.
func (in *Ingest) ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	routes, err := in.routes.RoutesForAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}

	// Pass 1: exact pair.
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

	// Pass 2: whole-account route.
	for _, r := range routes {
		if r.Active && r.Memo == nil && r.MemoType == nil {
			id := r.ID
			return &id, nil
		}
	}

	return nil, nil
}

// ProcessBlock is the skeleton of IMPLEMENTATION.md §4: for each transfer in
// the block, resolve a route, insert idempotently, then advance the cursor —
// all inside ONE database transaction supplied by the caller (FR-ING-9).
func (in *Ingest) ProcessBlock(ctx context.Context, chainID string, transfers []entity.Transfer) error {
	in.log.Info("ProcessBlock scaffold — wire adapter stream + tx boundary here",
		"chain_id", chainID, "transfers", len(transfers))
	return nil
}
