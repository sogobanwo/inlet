package repo

import (
	"context"
	"log/slog"
	"time"

	"github.com/jes-labs/wsp/internal/entity"
)

// routeReader is declared locally so repo does not depend on usecase
// (Go idiom: consumers declare the interfaces they need). *Postgres
// satisfies it, and it is structurally identical to usecase.RouteReader,
// so the decorator chain usecase -> LoggingRoutes -> Postgres wires cleanly.
type routeReader interface {
	RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error)
}

// LoggingRoutes decorates a route reader with timing logs, mirroring the
// starter's decorator pattern (usecase -> LoggingRepo -> PostgresRepo).
type LoggingRoutes struct {
	inner routeReader
	log   *slog.Logger
}

func NewLoggingRoutes(inner routeReader, log *slog.Logger) *LoggingRoutes {
	return &LoggingRoutes{inner: inner, log: log}
}

func (l *LoggingRoutes) RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error) {
	start := time.Now()
	out, err := l.inner.RoutesForAccount(ctx, accountID)
	l.log.Debug("repo.RoutesForAccount", "account_id", accountID,
		"routes", len(out), "took", time.Since(start), "err", err)
	return out, err
}
