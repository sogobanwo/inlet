package repo

import (
	"context"

	"github.com/jes-labs/wsp/internal/entity"
)

// MemoryRoutes is an in-memory RouteReader for unit tests.
type MemoryRoutes struct {
	Routes []entity.DepositRoute
}

func (m *MemoryRoutes) RoutesForAccount(_ context.Context, accountID string) ([]entity.DepositRoute, error) {
	var out []entity.DepositRoute
	for _, r := range m.Routes {
		if r.MonitoredAccountID == accountID {
			out = append(out, r)
		}
	}
	return out, nil
}
