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
	"github.com/jes-labs/inlet/internal/usecase"
)

// Run starts the API service.
func Run(cfg *config.Config, l *slog.Logger) error {
	db, err := OpenDB(cfg.Postgres.DSN())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	store := repo.NewPostgres(db)
	handlers := &ctrl.Handlers{Store: store}

	adminSvc := usecase.NewAdminService(store, store, l) // store satisfies both AdminCredentialStore and AdminSessionStore
	adminHandlers := &ctrl.AdminHandlers{Auth: adminSvc, Tx: store}
	validateSession := func(ctx context.Context, token string) (*ctrl.AdminIdentity, error) {
		id, err := adminSvc.ValidateSession(ctx, token)
		if err != nil || id == nil {
			return nil, err
		}
		return &ctrl.AdminIdentity{AdminUserID: id.AdminUserID, Role: id.Role}, nil
	}

	router := ctrl.NewRouter(l, handlers, adminHandlers, validateSession, cfg.RateLimit.PerMinute)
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
