// Command anchorer groups confirmed deposits into batches and publishes each
// batch's Merkle root to the proof-registry contract on Stellar.
//
// It is the only service with a signing key. The key pays network fees and
// publishes roots; it must never hold customer funds.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/adapters/soroban"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/logger"
)

const (
	anchorChainName = "stellar" // seeded in migrations/000001_baseline.sql
	maxBatchSize    = 1000
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "anchorer:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.New()
	if err != nil {
		return err
	}
	anchorCfg, err := config.NewAnchor()
	if err != nil {
		return err
	}
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-anchorer", cfg.App.Version, cfg.App.Env)

	registry, err := soroban.NewRegistry(anchorCfg.RPCURL, anchorCfg.Passphrase, anchorCfg.ContractID, anchorCfg.SecretKey)
	if err != nil {
		return err
	}
	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	store := repo.NewPostgres(db, repo.WithLogger(l))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	chainID, _, err := store.ChainByName(ctx, anchorChainName)
	if err != nil {
		return fmt.Errorf("resolve chain %s: %w", anchorChainName, err)
	}
	batcher := usecase.NewMerkleBatcher(store, store, l, maxBatchSize)
	anchorer := usecase.NewAnchorer(store, registry, chainID, l)

	interval := time.Duration(anchorCfg.IntervalSeconds) * time.Second
	l.Info("anchorer running", "contract", anchorCfg.ContractID, "account", registry.Address(), "interval", interval)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if _, err := batcher.IngestCandidates(ctx); err != nil {
			l.Error("collect deposits", "err", err)
		} else if _, _, _, err := batcher.CloseOpenBatch(ctx); err != nil {
			l.Error("close batch", "err", err)
		}
		if err := anchorer.AnchorPending(ctx, store); err != nil {
			l.Error("anchor", "err", err) // stays closed; retried next tick
		}
		select {
		case <-ctx.Done():
			l.Info("anchorer stopped")
			return nil
		case <-ticker.C:
		}
	}
}
