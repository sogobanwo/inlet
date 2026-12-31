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
	"github.com/jes-labs/inlet/internal/adapters/resend"
	"github.com/jes-labs/inlet/internal/adapters/stellar"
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
	finder := usecase.NewDepositFinder(stellar.New(cfg.Stellar.HorizonURLs), store, store, l)
	emails := usecase.Emails{PublicURL: cfg.Email.PublicURL}
	business, err := usecase.NewBusinessService(store, emails)
	if err != nil {
		return err
	}
	handlers := &ctrl.Handlers{Store: store, Lists: store, Finder: finder, Business: business, Status: store}

	adminSvc := usecase.NewAdminService(store, store, emails, l) // store satisfies both AdminCredentialStore and AdminSessionStore
	adminHandlers := &ctrl.AdminHandlers{Auth: adminSvc, Tx: store, Reader: store, Console: store, Emails: emails}
	validateSession := adminSvc.ValidateSession

	lookupAPIKey := func(ctx context.Context, keyHash string) (*ctrl.CustomerIdentity, error) {
		userID, env, found, err := store.APIKeyLookup(ctx, keyHash)
		if err != nil {
			return nil, err
		}
		if found {
			return &ctrl.CustomerIdentity{UserID: userID, Environment: env}, nil
		}
		// The dashboard calls /v1 with the signed-in person's session instead.
		who, err := store.BusinessSession(ctx, keyHash)
		if err != nil || who == nil {
			return nil, err
		}
		return &ctrl.CustomerIdentity{UserID: who.UserID, Environment: "sandbox", ReadOnly: !who.Role.CanWrite()}, nil
	}

	// Configure Gin release/debug mode based on environment setting if needed
	// gin.SetMode(gin.ReleaseMode)

	// ctrl.NewRouter returns a *gin.Engine which implements http.Handler
	router := ctrl.NewRouter(l, handlers, adminHandlers, validateSession, lookupAPIKey, cfg.RateLimit.PerMinute, cfg.App.Env)

	srv := &http.Server{
		Addr:              ":" + cfg.HTTP.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go usecase.NewMailer(store, emailSender(cfg, l), l).Run(ctx)

	errCh := make(chan error, 1)
	go func() {
		l.Info("http server starting", "port", cfg.HTTP.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		l.Info("shutting down http server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server forced to shutdown: %w", err)
		}
		l.Info("server exited cleanly")
		return nil
	}
}

// emailLog stands in for a real sender during development.
type emailLog struct{ log *slog.Logger }

func (e emailLog) SendEmail(_ context.Context, id string, m usecase.Email) error {
	e.log.Info("email not sent, no RESEND_API_KEY", "id", id, "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}

func emailSender(cfg *config.Config, l *slog.Logger) usecase.EmailSender {
	if cfg.Email.ResendKey == "" {
		if cfg.App.Env == "development" {
			return emailLog{l}
		}
		l.Error("RESEND_API_KEY is not set: no one can sign up, or sign in on a new device")
	}
	return &resend.Client{Key: cfg.Email.ResendKey, From: cfg.Email.From, ReplyTo: cfg.Email.SupportEmail}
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
