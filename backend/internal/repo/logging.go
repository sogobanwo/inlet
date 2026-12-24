package repo

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// routeReader  unchanged, see above.
type routeReader interface {
	RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error)
}

type LoggingRoutes struct {
	inner routeReader
	log   *slog.Logger
}

func NewLoggingRoutes(inner routeReader, log *slog.Logger) *LoggingRoutes {
	return &LoggingRoutes{inner: inner, log: log}
}

func (l *LoggingRoutes) RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error) {
	start := time.Now()
	out, err := l.inner.RoutesForAccount(ctx, accountID)
	l.log.Debug("repo.RoutesForAccount", "account_id", accountID,
		"routes", len(out), "took", time.Since(start), "err", err)
	return out, err
}

// LoggingBlockTxBeginner decorates a BlockTxBeginner with timing/outcome
// logs on every stage of a block's atomic transaction (FR-ING-9). Unlike
// routeReader above, this can't use the local-structural-interface trick:
// BeginBlockTx's return type must be the exact interface usecase.BlockTx for
// *Postgres to satisfy usecase.BlockTxBeginner in the first place, so repo
// already depends on usecase for that  referencing it again here costs
// nothing extra.
type LoggingBlockTxBeginner struct {
	inner usecase.BlockTxBeginner
	log   *slog.Logger
}

func NewLoggingBlockTxBeginner(inner usecase.BlockTxBeginner, log *slog.Logger) *LoggingBlockTxBeginner {
	return &LoggingBlockTxBeginner{inner: inner, log: log}
}

func (l *LoggingBlockTxBeginner) BeginBlockTx(ctx context.Context) (usecase.BlockTx, error) {
	tx, err := l.inner.BeginBlockTx(ctx)
	if err != nil {
		l.log.Error("repo.BeginBlockTx", "err", err)
		return nil, err
	}
	return &loggingBlockTx{inner: tx, log: l.log}, nil
}

type loggingBlockTx struct {
	inner usecase.BlockTx
	log   *slog.Logger
}

func (l *loggingBlockTx) ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	start := time.Now()
	id, err := l.inner.ResolveRoute(ctx, accountID, memoType, memo)
	l.log.Debug("blocktx.ResolveRoute", "account_id", accountID,
		"routed", id != nil, "took", time.Since(start), "err", err)
	return id, err
}

func (l *loggingBlockTx) InsertTransfer(ctx context.Context, t entity.Transfer) (bool, error) {
	start := time.Now()
	inserted, err := l.inner.InsertTransfer(ctx, t)
	l.log.Debug("blocktx.InsertTransfer", "tx_hash", t.TxHash, "event_index", t.EventIndex,
		"inserted", inserted, "took", time.Since(start), "err", err)
	return inserted, err
}

func (l *loggingBlockTx) AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
	start := time.Now()
	err := l.inner.AdvanceCursor(ctx, chainID, height, blockHash)
	l.log.Info("blocktx.AdvanceCursor", "chain_id", chainID, "height", height,
		"took", time.Since(start), "err", err)
	return err
}

func (l *loggingBlockTx) Commit() error {
	err := l.inner.Commit()
	l.log.Debug("blocktx.Commit", "err", err)
	return err
}

func (l *loggingBlockTx) Rollback() error {
	err := l.inner.Rollback()
	// Rollback() after a successful Commit() legitimately returns
	// sql.ErrTxDone  that's not a problem worth a warning log, just Go's
	// database/sql telling us the transaction already finished.
	if err != nil && err != sql.ErrTxDone {
		l.log.Warn("blocktx.Rollback", "err", err)
	}
	return err
}

type LoggingConfirmationTxBeginner struct {
	inner usecase.ConfirmationTxBeginner
	log   *slog.Logger
}

func NewLoggingConfirmationTxBeginner(inner usecase.ConfirmationTxBeginner, log *slog.Logger) *LoggingConfirmationTxBeginner {
	return &LoggingConfirmationTxBeginner{inner: inner, log: log}
}

func (l *LoggingConfirmationTxBeginner) BeginConfirmationTx(ctx context.Context) (usecase.ConfirmationTx, error) {
	tx, err := l.inner.BeginConfirmationTx(ctx)
	if err != nil {
		l.log.Error("repo.BeginConfirmationTx", "err", err)
		return nil, err
	}
	return &loggingConfirmationTx{inner: tx, log: l.log}, nil
}

type loggingConfirmationTx struct {
	inner usecase.ConfirmationTx
	log   *slog.Logger
}

func (l *loggingConfirmationTx) PollChain(ctx context.Context, chainID string, tip int64, confirmationsRequired int) ([]string, error) {
	start := time.Now()
	ids, err := l.inner.PollChain(ctx, chainID, tip, confirmationsRequired)
	l.log.Info("confirmationtx.PollChain", "chain_id", chainID, "tip", tip,
		"just_confirmed", len(ids), "took", time.Since(start), "err", err)
	return ids, err
}

func (l *loggingConfirmationTx) Commit() error {
	err := l.inner.Commit()
	l.log.Debug("confirmationtx.Commit", "err", err)
	return err
}

func (l *loggingConfirmationTx) Rollback() error {
	err := l.inner.Rollback()
	if err != nil && err != sql.ErrTxDone {
		l.log.Warn("confirmationtx.Rollback", "err", err)
	}
	return err
}
