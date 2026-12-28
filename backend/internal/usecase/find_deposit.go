package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
)

// ErrDepositNotFound covers every case the caller may not tell apart: no such
// transaction, a failed one, one that paid no watched address, and one that
// belongs to another customer.
var ErrDepositNotFound = errors.New("deposit not found")

const (
	DepositCredited = "credited" // attributed to the caller
	DepositUnrouted = "unrouted" // recorded, waiting for staff to attribute it
)

const (
	finderChain    = "stellar"
	finderDecimals = 7 // a Stellar protocol constant
)

// TransactionSource looks a transaction up on-chain by hash.
type TransactionSource interface {
	FindTransaction(ctx context.Context, hash string) (block adapters.Block, closedAt time.Time, err error)
	FinalityDepth() int
}

// FinderStore is what DepositFinder reads.
type FinderStore interface {
	MonitoredAccountResolver
	AssetResolver
	ChainByName(ctx context.Context, name string) (id string, confirmationsRequired int, err error)
	// RouteAt resolves a route as BlockTx.ResolveRoute does, but considers only
	// routes that already existed at the given time.
	RouteAt(ctx context.Context, accountID string, memoType, memo *string, at time.Time) (*string, error)
	// RecordedDeposits returns the caller's transfers in a transaction, and
	// whether any transfer in it is attributed to nobody.
	RecordedDeposits(ctx context.Context, chainID, txHash, userID, environment string) (mine []entity.CustomerTransfer, unrouted bool, err error)
}

// FoundDeposit is the outcome of a lookup.
type FoundDeposit struct {
	Status    string
	Transfers []entity.CustomerTransfer
}

// DepositFinder records deposits the live stream never saw, such as payments
// sent before an address was watched. It shares the ingester's idempotent
// insert, so finding a deposit twice, or while the ingester is recording it,
// stores and announces it once. It never moves the ingester's cursor.
type DepositFinder struct {
	source TransactionSource
	store  FinderStore
	txs    BlockTxBeginner
	log    *slog.Logger
}

func NewDepositFinder(source TransactionSource, store FinderStore, txs BlockTxBeginner, log *slog.Logger) *DepositFinder {
	return &DepositFinder{source: source, store: store, txs: txs, log: log}
}

// Find looks txHash up on-chain, records what it paid to watched addresses,
// and reports what the caller may know about it.
func (f *DepositFinder) Find(ctx context.Context, userID, environment, txHash string) (*FoundDeposit, error) {
	found, err := f.find(ctx, userID, environment, txHash)
	if err != nil && !errors.Is(err, ErrDepositNotFound) {
		f.log.Error("deposit lookup failed", "tx_hash", txHash, "err", err)
	}
	return found, err
}

func (f *DepositFinder) find(ctx context.Context, userID, environment, txHash string) (*FoundDeposit, error) {
	block, closedAt, err := f.source.FindTransaction(ctx, txHash)
	if errors.Is(err, adapters.ErrTransactionNotFound) {
		return nil, ErrDepositNotFound
	}
	if err != nil {
		return nil, err
	}

	chainID, confirmations, err := f.store.ChainByName(ctx, finderChain)
	if err != nil {
		return nil, err
	}
	mapper := NewTransferMapper(f.store, f.store, chainID, confirmations, f.source.FinalityDepth(), finderDecimals)
	transfers, _, err := mapper.MapBlock(ctx, block)
	if err != nil {
		return nil, err
	}
	if len(transfers) == 0 {
		return nil, ErrDepositNotFound
	}
	if err := f.record(ctx, transfers, closedAt); err != nil {
		return nil, err
	}

	// The recorded hash, not the requested one: they differ for a fee-bump.
	mine, unrouted, err := f.store.RecordedDeposits(ctx, chainID, transfers[0].TxHash, userID, environment)
	switch {
	case err != nil:
		return nil, err
	case len(mine) > 0:
		return &FoundDeposit{Status: DepositCredited, Transfers: mine}, nil
	case unrouted:
		return &FoundDeposit{Status: DepositUnrouted, Transfers: []entity.CustomerTransfer{}}, nil
	default:
		return nil, ErrDepositNotFound
	}
}

// record stores the transfers, routing each by the routes that existed when it
// was sent. Nobody can have been given a memo before its route existed, so a
// newer route matching an old payment is a coincidence. Memos are sequential,
// so crediting it would also let a customer create routes until one matched
// somebody else's old payment. Such payments stay unrouted for staff, as do
// payments that name two customers.
func (f *DepositFinder) record(ctx context.Context, transfers []entity.Transfer, sentAt time.Time) error {
	for i, t := range transfers {
		if t.ConflictingCustomer() {
			continue
		}
		routeID, err := f.store.RouteAt(ctx, t.MonitoredAccountID, t.MemoType, t.Memo, sentAt)
		if err != nil {
			return fmt.Errorf("resolve route for %s#%d: %w", t.TxHash, t.EventIndex, err)
		}
		transfers[i].DepositRouteID = routeID
	}

	tx, err := f.txs.BeginBlockTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	recovered := 0
	for _, t := range transfers {
		inserted, err := tx.InsertTransfer(ctx, t)
		if err != nil {
			return fmt.Errorf("insert transfer %s#%d: %w", t.TxHash, t.EventIndex, err)
		}
		if inserted {
			recovered++
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if recovered > 0 {
		f.log.Info("recovered missed deposits", "tx_hash", transfers[0].TxHash, "count", recovered)
	}
	return nil
}
