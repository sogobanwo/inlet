package usecase

import (
	"context"
	"database/sql"
	"io"
	"log/slog"

	"github.com/jes-labs/inlet/internal/entity"
)

// memoryRoutes is an in-memory RouteReader for usecase's own unit tests.
// Lives here (not in internal/repo) so repo is free to depend on usecase
// (repo.Postgres implements usecase.BlockTxBeginner) without a cycle:
// _test.go files are never importable by other packages, so a test double
// for a usecase-owned interface can never leak back into repo's import graph.
type memoryRoutes struct {
	Routes []entity.DepositRoute
}

func (m *memoryRoutes) RoutesForAccount(_ context.Context, accountID string) ([]entity.DepositRoute, error) {
	var out []entity.DepositRoute
	for _, r := range m.Routes {
		if r.MonitoredAccountID == accountID {
			out = append(out, r)
		}
	}
	return out, nil
}

func testLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type cursorCall struct {
	chainID   string
	height    int64
	blockHash string
}

// fakeBlockTx is an in-memory BlockTx double for testing ProcessBlock's
// orchestration logic in isolation from any real database. It records every
// call so tests can assert on ordering and on what did (or didn't) happen.
type fakeBlockTx struct {
	resolveRouteFunc func(ctx context.Context, accountID string, memoType, memo *string) (*string, error)
	insertErr        error
	advanceCursorErr error
	commitErr        error

	insertedTransfers  []entity.Transfer
	advanceCursorCalls []cursorCall
	committed          bool
	rolledBack         bool
}

func (f *fakeBlockTx) ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	if f.resolveRouteFunc != nil {
		return f.resolveRouteFunc(ctx, accountID, memoType, memo)
	}
	return nil, nil
}

func (f *fakeBlockTx) InsertTransfer(ctx context.Context, t entity.Transfer) (bool, error) {
	if f.insertErr != nil {
		return false, f.insertErr
	}
	f.insertedTransfers = append(f.insertedTransfers, t)
	return true, nil
}

func (f *fakeBlockTx) AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
	f.advanceCursorCalls = append(f.advanceCursorCalls, cursorCall{chainID, height, blockHash})
	return f.advanceCursorErr
}

func (f *fakeBlockTx) Commit() error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeBlockTx) Rollback() error {
	if f.committed {
		return sql.ErrTxDone // mirrors real database/sql behavior post-commit
	}
	f.rolledBack = true
	return nil
}

type fakeBlockTxBeginner struct {
	tx       *fakeBlockTx
	beginErr error
}

func (f *fakeBlockTxBeginner) BeginBlockTx(ctx context.Context) (BlockTx, error) {
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}

// --- ConfirmationPoller doubles ---

type fakeChainTipReader struct {
	tipFunc func(ctx context.Context, chainID string) (int64, error)
}

func (f *fakeChainTipReader) TipHeight(ctx context.Context, chainID string) (int64, error) {
	if f.tipFunc != nil {
		return f.tipFunc(ctx, chainID)
	}
	return 0, nil
}

type fakeConfirmationTx struct {
	pollFunc   func(ctx context.Context, chainID string, tip int64, confirmationsRequired int) ([]string, error)
	commitErr  error
	committed  bool
	rolledBack bool
}

func (f *fakeConfirmationTx) PollChain(ctx context.Context, chainID string, tip int64, confirmationsRequired int) ([]string, error) {
	if f.pollFunc != nil {
		return f.pollFunc(ctx, chainID, tip, confirmationsRequired)
	}
	return nil, nil
}

func (f *fakeConfirmationTx) Commit() error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeConfirmationTx) Rollback() error {
	if f.committed {
		return sql.ErrTxDone
	}
	f.rolledBack = true
	return nil
}

type fakeConfirmationTxBeginner struct {
	tx       *fakeConfirmationTx
	beginErr error
	calls    int
}

func (f *fakeConfirmationTxBeginner) BeginConfirmationTx(ctx context.Context) (ConfirmationTx, error) {
	f.calls++
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}
