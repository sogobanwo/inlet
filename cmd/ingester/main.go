// The ingester scaffold: wire the adapter's Blocks stream through
// usecase.Ingest per IMPLEMENTATION.md §4 (one DB transaction per block:
// transfers + cursor — FR-ING-9).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/adapters/stellar"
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
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-ingester", cfg.App.Version, cfg.App.Env)

	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		l.Error("db", "err", err)
		os.Exit(1)
	}

	defer func() { _ = db.Close() }()

	store := repo.NewPostgres(db)
	routes := repo.NewLoggingRoutes(store, l)
	txs := repo.NewLoggingBlockTxBeginner(store, l)
	ing := usecase.NewIngest(routes, txs, l)

	// Dynamically load the configured slice array instead of a single string
	adapter := stellar.New(cfg.Stellar.HorizonURLs)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	l.Info("ingester scaffold running — implement the block loop (§4)",
		"adapter_finality_depth", adapter.FinalityDepth(),
		"configured_providers", len(cfg.Stellar.HorizonURLs))
	_ = ing // wire: for block := range adapter.Blocks(ctx, cursor) { ... }

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			l.Info("ingester stopped")
			return
		case <-ticker.C:
			l.Debug("heartbeat")
		}
	}
}
