// Package repo contains data-access implementations. Postgres is the real
// one; MemoryRoutes backs unit tests (mirrors the starter's repo/memory.go).
package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jes-labs/wsp/internal/entity"
	"github.com/jes-labs/wsp/internal/repo/sqlcgen"
	"github.com/jes-labs/wsp/internal/usecase"
)

// Postgres additionally holds a base sqlcgen.Queries for non-transactional
// reads; BeginBlockTx rebinds queries to a *sql.Tx for the atomic path.
type Postgres struct {
	db      *sql.DB
	queries *sqlcgen.Queries
}

func NewPostgres(db *sql.DB) *Postgres {
	return &Postgres{db: db, queries: sqlcgen.New(db)}
}

func (p *Postgres) BeginBlockTx(ctx context.Context) (usecase.BlockTx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &postgresBlockTx{tx: tx, q: p.queries.WithTx(tx)}, nil
}

type postgresBlockTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

func (b *postgresBlockTx) ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	acctID, err := uuid.Parse(accountID)
	if err != nil {
		return nil, fmt.Errorf("invalid account id %q: %w", accountID, err)
	}
	id, err := b.q.ResolveRoute(ctx, sqlcgen.ResolveRouteParams{
		MonitoredAccountID: acctID,
		MemoType:           toNull(memoType),
		Memo:               toNull(memo),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // no match — expected, not an error (FR-ING-2)
	}
	if err != nil {
		return nil, err
	}
	s := id.String()
	return &s, nil
}

func (b *postgresBlockTx) InsertTransfer(ctx context.Context, t entity.Transfer) (bool, error) {
	chainID, err := uuid.Parse(t.ChainID)
	if err != nil {
		return false, fmt.Errorf("invalid chain id %q: %w", t.ChainID, err)
	}
	acctID, err := uuid.Parse(t.MonitoredAccountID)
	if err != nil {
		return false, fmt.Errorf("invalid monitored_account_id %q: %w", t.MonitoredAccountID, err)
	}
	assetID, err := uuid.Parse(t.AssetID)
	if err != nil {
		return false, fmt.Errorf("invalid asset id %q: %w", t.AssetID, err)
	}
	routeID, err := toNullUUID(t.DepositRouteID)
	if err != nil {
		return false, fmt.Errorf("invalid deposit_route_id: %w", err)
	}

	id, err := b.q.InsertTransfer(ctx, sqlcgen.InsertTransferParams{
		ChainID:            chainID,
		MonitoredAccountID: acctID,
		DepositRouteID:     routeID,
		AssetID:            assetID,
		TxHash:             t.TxHash,
		EventIndex:         int32(t.EventIndex),
		OuterTxHash:        toNull(t.OuterTxHash),
		FromAddress:        t.From,
		ToAddress:          t.To,
		MemoType:           toNull(t.MemoType),
		Memo:               toNull(t.Memo),
		AmountRaw:          t.AmountRaw,
		Status:             t.Status,
		BlockHeight:        toNullI64(t.BlockHeight),
		BlockHash:          toNull(t.BlockHash),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // ON CONFLICT DO NOTHING — idempotent replay (FR-ING-1)
	}
	if err != nil {
		return false, err
	}
	_ = id
	return true, nil
}

func (b *postgresBlockTx) AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
	id, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	n, err := b.q.AdvanceCursor(ctx, sqlcgen.AdvanceCursorParams{
		ChainID:                id,
		LastProcessedHeight:    height,
		LastProcessedBlockHash: nullIfEmpty(blockHash),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("advance cursor: no chain_sync_status row for chain %s (missing seed row?)", chainID)
	}
	return nil
}

func (b *postgresBlockTx) Commit() error   { return b.tx.Commit() }
func (b *postgresBlockTx) Rollback() error { return b.tx.Rollback() }

func toNullUUID(s *string) (uuid.NullUUID, error) {
	if s == nil {
		return uuid.NullUUID{}, nil
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	return uuid.NullUUID{UUID: id, Valid: true}, nil
}

func nullIfEmpty(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
} // RoutesForAccount feeds usecase.Ingest.ResolveRoute (reference path).
func (p *Postgres) RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT id, monitored_account_id, chain_id, wallet_id, memo_type, memo, active
		FROM deposit_routes
		WHERE monitored_account_id = $1`, accountID)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var out []entity.DepositRoute
	for rows.Next() {
		var r entity.DepositRoute
		var memoType, memo sql.NullString
		if err := rows.Scan(&r.ID, &r.MonitoredAccountID, &r.ChainID, &r.WalletID, &memoType, &memo, &r.Active); err != nil {
			return nil, err
		}
		r.MemoType, r.Memo = fromNull(memoType), fromNull(memo)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResolveRouteSQL is the ingest hot path: FR-ING-3 precedence in one query.
// ORDER BY (memo IS NULL) sorts the exact pair (false) before the wildcard.
// Passing NULL memo params NULL-filters the pair branch, leaving only the
// whole-account route eligible — correct by construction.
func (p *Postgres) ResolveRouteSQL(ctx context.Context, accountID string, memoType, memo *string) (*string, error) {
	var id string
	err := p.db.QueryRowContext(ctx, `
		SELECT id
		FROM deposit_routes
		WHERE monitored_account_id = $1 AND active
		  AND (memo IS NULL OR (memo_type = $2 AND memo = $3))
		ORDER BY (memo IS NULL)
		LIMIT 1`, accountID, toNull(memoType), toNull(memo)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // unrouted: record anyway (FR-ING-2)
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// InsertTransfer is idempotent against (chain_id, tx_hash, event_index)
// (FR-ING-1): re-processing a block is safe; conflicts report inserted=false.
func (p *Postgres) InsertTransfer(ctx context.Context, t entity.Transfer) (bool, error) {
	var id string
	err := p.db.QueryRowContext(ctx, `
		INSERT INTO transactions (
			chain_id, monitored_account_id, deposit_route_id, asset_id,
			tx_hash, event_index, outer_tx_hash, from_address, to_address,
			memo_type, memo, amount_raw, status, block_height, block_hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (chain_id, tx_hash, event_index) DO NOTHING
		RETURNING id`,
		t.ChainID, t.MonitoredAccountID, toNull(t.DepositRouteID), t.AssetID,
		t.TxHash, t.EventIndex, toNull(t.OuterTxHash), t.From, t.To,
		toNull(t.MemoType), toNull(t.Memo), t.AmountRaw, t.Status,
		toNullI64(t.BlockHeight), toNull(t.BlockHash),
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // conflict: already ingested
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// AdvanceCursor checkpoints the ingester (FR-CHN-4). Call in the same DB
// transaction as the block's inserts (FR-ING-9).
func (p *Postgres) AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
	_, err := p.db.ExecContext(ctx, `
		UPDATE chain_sync_status
		SET last_processed_height = $2,
		    last_processed_block_hash = $3,
		    sync_status = 'healthy',
		    last_error = NULL
		WHERE chain_id = $1`, chainID, height, blockHash)
	return err
}

// ClaimDueWebhooks locks a batch of deliverable events for this worker
// (FR-WHK-4). Must run inside the caller's transaction: SKIP LOCKED is what
// lets multiple dispatcher replicas share the queue safely.
func (p *Postgres) ClaimDueWebhooks(ctx context.Context, tx *sql.Tx, limit int) ([]entity.WebhookEvent, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, webhook_endpoint_id, event_type, payload, delivery_status, retry_count
		FROM webhook_events
		WHERE delivery_status = 'pending'
		  AND (next_retry_at IS NULL OR next_retry_at <= now())
		ORDER BY created_at
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	var out []entity.WebhookEvent
	for rows.Next() {
		var e entity.WebhookEvent
		if err := rows.Scan(&e.ID, &e.EndpointID, &e.EventType, &e.Payload, &e.DeliveryStatus, &e.RetryCount); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func toNull(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func toNullI64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func fromNull(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}
