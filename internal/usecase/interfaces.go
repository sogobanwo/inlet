package usecase

import (
	"context"

	"github.com/jes-labs/inlet/internal/entity"
)

// RouteReader supplies candidate routes for an account. This is the
// reference implementation and contract-test target (Ingest.ResolveRoute).
// The ingest hot path resolves routes transactionally instead, via
// BlockTx.ResolveRoute (see interfaces.go / repo.postgresBlockTx)  a
// single query run inside the block's own transaction (FR-ING-9), not
// through this interface.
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

// BlockTx is one atomic unit of work for ING-4 / FR-ING-9: N route-resolve +
// insert pairs, then a single cursor advance, all committed or rolled back
// together. A BlockTx must be committed or rolled back exactly once.
type BlockTx interface {
	// ResolveRoute returns (nil, nil) when no route matches  that is a
	// valid, expected outcome (FR-ING-2), not an error. A non-nil error means
	// the resolution itself failed and the caller should abort the block.
	ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error)
	InsertTransfer(ctx context.Context, t entity.Transfer) (inserted bool, err error)
	AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error
	Commit() error
	Rollback() error
}

// BlockTxBeginner starts a BlockTx. Implemented by repo.Postgres.
type BlockTxBeginner interface {
	BeginBlockTx(ctx context.Context) (BlockTx, error)
}

// ChainTipReader supplies the confirmation poller's tip proxy
// chain_sync_status.last_processed_height, deliberately NOT a live RPC
// call. This keeps confirmation counting coherent with what the ingester
// has actually scanned: a transfer can never be reported more-confirmed
// than the ingester's own view of the chain.
type ChainTipReader interface {
	TipHeight(ctx context.Context, chainID string) (int64, error)
}

// ConfirmationTx is one atomic confirmation-poll tick for a single chain:
// recompute confirmations against tip, flip newly-final rows to
// 'confirmed', and enqueue exactly one tx.confirmed webhook per active
// endpoint owned by each just-confirmed, ROUTED transfer's wallet  all in
// one DB transaction (mirrors BlockTx's atomicity pattern, IMPLEMENTATION.md
// §4.2).
//
// Unrouted transfers that become confirmed still flip status (recorded per
// FR-ING-2's record-first philosophy) but do NOT enqueue a webhook  there
// is no wallet to notify. Late routing (T14b) does not retroactively fire a
// catch-up tx.confirmed.
type ConfirmationTx interface {
	PollChain(ctx context.Context, chainID string, tip int64, confirmationsRequired int) (justConfirmedIDs []string, err error)
	Commit() error
	Rollback() error
}

type ConfirmationTxBeginner interface {
	BeginConfirmationTx(ctx context.Context) (ConfirmationTx, error)
}
