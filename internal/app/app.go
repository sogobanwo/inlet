// Package app wires config -> logger -> db -> repos -> usecases -> router and
// owns graceful shutdown, mirroring the starter's internal/app.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"

	"github.com/jes-labs/inlet/config"
	ctrl "github.com/jes-labs/inlet/internal/controller/http"
	"github.com/jes-labs/inlet/internal/repo"
)

// Run starts the API service.
func Run(cfg *config.Config, l *slog.Logger) error {
	if err := RunMigrations(cfg.Postgres.DSN(), "migrations", l); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	db, err := OpenDB(cfg.Postgres.DSN())
	if err != nil {
		return err
	}

	defer func() { _ = db.Close() }()

	store := repo.NewPostgres(db)
	handlers := &ctrl.Handlers{Store: store}
	router := ctrl.NewRouter(l, handlers, cfg.RateLimit.PerMinute)

	srv := &http.Server{
		Addr:              ":" + cfg.HTTP.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		l.Info("http server starting", "port", cfg.HTTP.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		l.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// OpenDB opens and pings Postgres with a short retry loop (compose startup).
func OpenDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 10; i++ {
		if err = db.Ping(); err == nil {
			return db, nil
		}
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("postgres unreachable: %w", err)
}
