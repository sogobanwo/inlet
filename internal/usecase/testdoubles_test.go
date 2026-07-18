package usecase

import (
	"context"

	"github.com/jes-labs/wsp/internal/entity"
)

// memoryRoutes is an in-memory RouteReader for usecase's own unit tests.
// Lives here (not in internal/repo) so repo is free to depend on usecase
// (repo.Postgres implements usecase.BlockTxBeginner) without a cycle:
// _test.go files are never importable by other packages, so a test double
// for a usecase-owned interface can never leak back into repo's import graph.
type memoryRoutes struct {
	Routes []entity.DepositRoute
}

func (m *memoryRoutes) RoutesForAccount(_ context.Context, accountID string) ([]entity.DepositRoute, error) {
	var out []entity.DepositRoute
	for _, r := range m.Routes {
		if r.MonitoredAccountID == accountID {
			out = append(out, r)
		}
	}
	return out, nil
}
