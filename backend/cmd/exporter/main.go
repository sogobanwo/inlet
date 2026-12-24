// The metrics exporter (OPS-1): serves the runbook gauges (IMPLEMENTATION.md
// section 12) read from the admin monitoring views. It connects as svc_metrics,
// which can SELECT those three views and nothing else.
//
// /metrics is unauthenticated: bind it to the internal network only and never
// publish its port to the host or the internet. Prometheus scrapes it over the
// compose network.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/internal/metrics"
	"github.com/jes-labs/inlet/pkg/logger"
)

func main() {
	cfg, err := config.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-exporter", cfg.App.Version, cfg.App.Env)

	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		l.Error("db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(metrics.NewDBSource(db)))

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{
		// A failed read answers 500 so Prometheus marks the target down.
		ErrorHandling: promhttp.HTTPErrorOnError,
	}))

	srv := &http.Server{
		Addr:              ":" + cfg.Exporter.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	l.Info("exporter listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		l.Error("exporter", "err", err)
		os.Exit(1)
	}
	l.Info("exporter stopped")
}
