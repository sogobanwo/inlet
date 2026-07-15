package usecase

import (
	"context"

	"github.com/jes-labs/wsp/internal/entity"
)

// RouteReader supplies candidate routes for an account. The Postgres
// implementation also exposes an optimized single-query resolver
// (repo.Postgres.ResolveRouteSQL) used on the ingest hot path; Ingest.
// ResolveRoute below is the reference implementation and contract-test target.
type RouteReader interface {
	RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error)
}

// TransferWriter persists transfers idempotently (FR-ING-1).
type TransferWriter interface {
	InsertTransfer(ctx context.Context, t entity.Transfer) (inserted bool, err error)
}

// CursorWriter checkpoints the per-chain ingester cursor (FR-CHN-4).
// Must be called in the same DB transaction as the block's inserts (FR-ING-9).
type CursorWriter interface {
	AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error
}
