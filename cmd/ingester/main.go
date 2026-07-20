// The ingester: wires the adapter's Blocks stream through usecase.Ingest
// per IMPLEMENTATION.md §4. ING-5 fills the gap between the two: mapBlock
// resolves each adapters.Transfer's monitored account and asset before
// ProcessBlock's atomic per-block transaction runs.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/adapters/stellar"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/logger"
)

// stellarChainName must match the seeded row in migrations/000001_baseline.sql.
const stellarChainName = "stellar"

// stellarDecimals is a Stellar protocol constant, not a lookup — every
// asset on Stellar, native or issued, uses 7 decimal places (ING-7). This
// binary is intentionally Stellar-specific; a future non-Stellar adapter
// needs its own decimals source.
const stellarDecimals = 7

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

	adapter := stellar.New(cfg.Stellar.HorizonURLs)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	chainID, confirmationsRequired, err := store.ChainByName(ctx, stellarChainName)
	if err != nil {
		l.Error("resolve chain", "chain_name", stellarChainName, "err", err)
		os.Exit(1)
	}

	// last_processed_height is already-committed work (FR-ING-9); resume
	// from the block after it.
	startHeight, err := store.TipHeight(ctx, chainID)
	if err != nil {
		l.Error("resolve starting cursor", "chain_id", chainID, "err", err)
		os.Exit(1)
	}
	fromHeight := startHeight + 1

	l.Info("ingester starting block loop",
		"chain_id", chainID, "chain_name", stellarChainName,
		"adapter_finality_depth", adapter.FinalityDepth(),
		"confirmations_required", confirmationsRequired,
		"configured_providers", len(cfg.Stellar.HorizonURLs),
		"resume_from_height", fromHeight)

	blocks, err := adapter.Blocks(ctx, fromHeight)
	if err != nil {
		l.Error("start block stream", "err", err)
		os.Exit(1)
	}

	for {
		select {
		case <-ctx.Done():
			l.Info("ingester stopped")
			return
		case block, ok := <-blocks:
			if !ok {
				l.Warn("block stream closed")
				return
			}
			transfers, skipped := mapBlock(ctx, store, store, l, chainID, confirmationsRequired, adapter.FinalityDepth(), block)
			if err := ing.ProcessBlock(ctx, chainID, block.Height, block.Hash, transfers); err != nil {
				l.Error("process block", "chain_id", chainID, "height", block.Height, "err", err)
				continue
			}
			l.Info("block processed", "chain_id", chainID, "height", block.Height,
				"transfers", len(transfers), "skipped_unmonitored", skipped)
		}
	}
}

// mapBlock converts one adapter Block into the []entity.Transfer
// ProcessBlock needs (ING-5). Both lookups below run fresh per block, never
// cached, so newly-added monitored accounts (ING-8) are picked up without
// an ingester restart.
//
// Status/confirmations at insert: adapters with FinalityDepth() <= 1 only
// ever emit already-final data (Stellar's ledgers close with instant
// finality), so those transfers record 'confirmed' immediately rather than
// 'pending' + waiting on the poller (IMPLEMENTATION.md §4). A future
// reorg-prone chain (FinalityDepth() > 1) would insert 'pending' and let
// the confirmation poller (ING-6) catch up.
func mapBlock(ctx context.Context, accounts usecase.MonitoredAccountResolver, assets usecase.AssetResolver, l *slog.Logger, chainID string, confirmationsRequired, finalityDepth int, block adapters.Block) ([]entity.Transfer, int) {
	blockHeight := block.Height
	blockHash := block.Hash

	var out []entity.Transfer
	skipped := 0

	for _, t := range block.Transfers {
		acctID, err := accounts.MonitoredAccountID(ctx, chainID, t.To)
		if err != nil {
			l.Error("resolve monitored account", "chain_id", chainID, "to", t.To, "err", err)
			continue
		}
		if acctID == nil {
			skipped++
			continue
		}

		assetID, err := assets.ResolveAsset(ctx, chainID, t.Asset.Symbol, t.Asset.ContractOrIssuer, stellarDecimals)
		if err != nil {
			l.Error("resolve asset", "chain_id", chainID, "symbol", t.Asset.Symbol, "err", err)
			continue
		}

		transfer := entity.Transfer{
			ChainID:            chainID,
			MonitoredAccountID: *acctID,
			AssetID:            assetID,
			TxHash:             t.TxHash,
			EventIndex:         t.EventIndex,
			OuterTxHash:        t.OuterTxHash,
			From:               t.From,
			To:                 t.To,
			MemoType:           t.MemoType,
			Memo:               t.Memo,
			AmountRaw:          t.AmountRaw.String(),
			BlockHeight:        &blockHeight,
			BlockHash:          &blockHash,
		}

		if finalityDepth <= 1 {
			transfer.Status = "confirmed"
			transfer.Confirmations = confirmationsRequired
		} else {
			transfer.Status = "pending"
		}

		out = append(out, transfer)
	}

	return out, skipped
}
