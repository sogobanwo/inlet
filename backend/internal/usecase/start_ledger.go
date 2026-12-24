package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
)

// CursorInitializer moves the cursor of a chain that has never processed a
// block, and reports whether it did.
type CursorInitializer interface {
	InitCursor(ctx context.Context, chainID string, height int64) (bool, error)
}

// ApplyStartLedger makes setting (a ledger number, "latest", or "" for no
// change) the first ledger a new chain processes. It never moves an existing
// cursor.
func ApplyStartLedger(ctx context.Context, store CursorInitializer, chainID, setting string, latest func(context.Context) (int64, error), log *slog.Logger) error {
	if setting == "" {
		return nil
	}
	var first int64
	var err error
	if setting == "latest" {
		first, err = latest(ctx)
	} else {
		first, err = strconv.ParseInt(setting, 10, 64)
	}
	if err != nil {
		return fmt.Errorf("resolve start ledger %q: %w", setting, err)
	}
	if first < 1 {
		return fmt.Errorf("start ledger must be at least 1, got %d", first)
	}

	moved, err := store.InitCursor(ctx, chainID, first-1)
	if err != nil {
		return fmt.Errorf("initialize cursor: %w", err)
	}
	if moved {
		log.Info("starting new chain at ledger", "chain_id", chainID, "first_ledger", first)
	}
	return nil
}
