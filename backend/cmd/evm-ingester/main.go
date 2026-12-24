package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/adapters/evm"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/logger"
)

const (
	defaultChainName = "ethereum"
	evmDecimals      = 18
)

func main() {
	chainFlag := flag.String("chain", "", "EVM chain name to ingest (ethereum, polygon)")
	flag.Parse()

	chainName := *chainFlag
	if chainName == "" {
		chainName = os.Getenv("CHAIN_NAME")
	}
	if chainName == "" {
		chainName = defaultChainName
	}

	cfg, err := config.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-evm-ingester-"+chainName, cfg.App.Version, cfg.App.Env)

	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		l.Error("db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	store := repo.NewPostgres(db, repo.WithLogger(l))
	routes := repo.NewLoggingRoutes(store, l)
	txs := repo.NewLoggingBlockTxBeginner(store, l)
	ing := usecase.NewIngest(routes, txs, l)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	chainID, confirmationsRequired, err := store.ChainByName(ctx, chainName)
	if err != nil {
		l.Error("resolve chain", "chain_name", chainName, "err", err)
		os.Exit(1)
	}

	var rpcURLs []string
	nativeSymbol := "ETH"
	switch chainName {
	case "polygon":
		rpcURLs = cfg.EVM.PolygonURLs
		nativeSymbol = "POL"
	default:
		rpcURLs = cfg.EVM.EthereumURLs
		nativeSymbol = "ETH"
	}

	evmAdapter := evm.New(evm.Config{
		URLs:          rpcURLs,
		ChainName:     chainName,
		NativeSymbol:  nativeSymbol,
		FinalityDepth: confirmationsRequired,
	})

	reconciler := usecase.NewReorgReconciler(store, evmAdapter, l)
	mapper := usecase.NewTransferMapper(store, store, chainID, confirmationsRequired, evmAdapter.FinalityDepth(), evmDecimals)
	runner := usecase.NewIngestRunner(usecase.DefaultRunnerConfig(), evmAdapter, store, ing, mapper, chainID, l).WithReconciler(reconciler)

	l.Info("evm ingester starting",
		"chain_id", chainID, "chain_name", chainName,
		"adapter_finality_depth", evmAdapter.FinalityDepth(),
		"confirmations_required", confirmationsRequired,
		"configured_providers", len(rpcURLs))

	runner.Run(ctx)
	l.Info("evm ingester stopped", "chain_name", chainName)
}
