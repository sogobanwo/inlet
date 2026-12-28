package repo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
)

// RouteAt implements usecase.FinderStore. It is the ResolveRoute query limited
// to routes created by the given time.
func (p *Postgres) RouteAt(ctx context.Context, accountID string, memoType, memo *string, at time.Time) (*string, error) {
	var id string
	err := p.db.QueryRowContext(ctx, `
		SELECT id
		FROM deposit_routes
		WHERE monitored_account_id = $1 AND active AND created_at <= $4
		  AND (memo IS NULL OR (memo_type = $2 AND memo = $3))
		ORDER BY (memo IS NULL)
		LIMIT 1`, accountID, toNull(memoType), toNull(memo), at).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// RecordedDeposits implements usecase.FinderStore. Transfers attributed to
// another customer are left out entirely.
func (p *Postgres) RecordedDeposits(ctx context.Context, chainID, txHash, userID, environment string) ([]entity.CustomerTransfer, bool, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT id, deposit_route_id IS NULL
		FROM transactions
		WHERE chain_id = $1 AND tx_hash = $2
		ORDER BY event_index`, chainID, txHash)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()

	var routed []string
	anyUnrouted := false
	for rows.Next() {
		var id string
		var unrouted bool
		if err := rows.Scan(&id, &unrouted); err != nil {
			return nil, false, err
		}
		if unrouted {
			anyUnrouted = true
		} else {
			routed = append(routed, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	var mine []entity.CustomerTransfer
	for _, id := range routed {
		transfer, err := p.GetTransferForCustomer(ctx, id, userID, environment)
		if err != nil {
			return nil, false, err
		}
		if transfer != nil {
			mine = append(mine, *transfer)
		}
	}
	return mine, anyUnrouted, nil
}
