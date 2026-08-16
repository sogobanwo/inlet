// The webhook dispatcher scaffold: claim due events with FOR UPDATE SKIP
// LOCKED (repo.ClaimDueWebhooks), deliver with the HMAC signature header,
// and schedule retries per usecase.BackoffSchedule (IMPLEMENTATION.md §8).
package main

import (
	"context"
	"fmt"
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
	l := logger.New(cfg.Log.Level, cfg.App.Name+"-dispatcher", cfg.App.Version, cfg.App.Env)

	db, err := app.OpenDB(cfg.Postgres.DSN())
	if err != nil {
		l.Error("db", "err", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	store := repo.NewPostgres(db) // SSRF-safe HTTPS-only client by default
	dispatcher := usecase.NewWebhookDispatcher(store, l)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	l.Info("dispatcher running", "backoff_steps", len(usecase.BackoffSchedule))

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			l.Info("dispatcher stopped")
			return
		case <-ticker.C:
			delivered, retried, failedTerminal, err := dispatcher.RunOnce(ctx)
			if err != nil {
				l.Error("dispatch run", "err", err)
				continue
			}
			if delivered+retried+failedTerminal > 0 {
				l.Info("dispatch tick", "delivered", delivered, "retried", retried, "failed_terminal", failedTerminal)
			}
		}
	}
}
