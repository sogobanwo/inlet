// The confirmation poller (ING-6, IMPLEMENTATION.md §4.2): recompute
// confirmations against the ingester's own cursor (tip proxy  see
// usecase.ChainTipReader for why this is never a live RPC call) and flip
// pending transfers to confirmed at the chain's threshold, enqueueing
// tx.confirmed webhooks for routed transfers in the same DB transaction.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/logger"
)

func main() {
	cfg, err := config.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-poller", cfg.App.Version, cfg.App.Env)

	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		l.Error("db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	store := repo.NewPostgres(db)
	txs := repo.NewLoggingConfirmationTxBeginner(store, l)
	poller := usecase.NewConfirmationPoller(store, txs, l) // store satisfies usecase.ChainTipReader

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Fixed literal, matching the ingester/dispatcher scaffolds' existing
	// convention (30s / 5s tickers, neither config-driven) rather than
	// introducing a new config field here. Revisit if per-environment
	// tuning becomes necessary.
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	l.Info("poller running")

	for {
		select {
		case <-ctx.Done():
			l.Info("poller stopped")
			return
		case <-ticker.C:
			runTick(ctx, store, poller, l)
		}
	}
}

// runTick polls every active chain once. One chain's failure is logged and
// skipped, never allowed to block the others  a stuck/halted chain
// shouldn't stall confirmation processing for every other chain.
func runTick(ctx context.Context, store *repo.Postgres, poller *usecase.ConfirmationPoller, l *slog.Logger) {
	chains, err := store.ActiveChains(ctx)
	if err != nil {
		l.Error("list active chains", "err", err)
		return
	}
	for _, c := range chains {
		if err := poller.PollChain(ctx, c.ID, c.ConfirmationsRequired); err != nil {
			l.Error("poll chain", "chain_id", c.ID, "chain_name", c.Name, "err", err)
		}
	}
}
