// Package repo contains data-access implementations. Postgres is the real
// one; MemoryRoutes backs unit tests (mirrors the starter's repo/memory.go).
package repo

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/lib/pq"
	"github.com/sqlc-dev/pqtype"
	"golang.org/x/crypto/bcrypt"
)

// Postgres additionally holds a base sqlcgen.Queries for non-transactional
// reads; BeginBlockTx rebinds queries to a *sql.Tx for the atomic path.
// httpClient is used for webhook delivery (WHK-2) SSRF-safe by default
// (see webhook_transport.go), overridable via WithHTTPClient for tests.
type Postgres struct {
	db         *sql.DB
	queries    *sqlcgen.Queries
	httpClient *http.Client
	log        *slog.Logger
}

func WithLogger(l *slog.Logger) PostgresOption {
	return func(p *Postgres) { p.log = l }
}

type PostgresOption func(*Postgres)

func WithHTTPClient(c *http.Client) PostgresOption {
	return func(p *Postgres) { p.httpClient = c }
}

func NewPostgres(db *sql.DB, opts ...PostgresOption) *Postgres {
	p := &Postgres{
		db: db, queries: sqlcgen.New(db),
		httpClient: newSecureWebhookHTTPClient(10 * time.Second),
		log:        slog.Default(),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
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
		return nil, nil // no match  expected, not an error (FR-ING-2)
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
		Confirmations:      int32(t.Confirmations),
		MuxedID:            toNull(t.MuxedID),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // ON CONFLICT DO NOTHING idempotent replay (FR-ING-1)
	}
	if err != nil {
		return false, err
	}

	// Instant-finality chains (Stellar) insert transfers already confirmed, so
	// the poller, which only sees pending rows, never announces them. Enqueue
	// here, in the block's own transaction. A replayed block returns no row
	// above, so each transfer is announced once.
	if t.Status == "confirmed" {
		if err := enqueueTransferWebhook(ctx, b.q, "tx.confirmed", id, routeID); err != nil {
			return false, fmt.Errorf("enqueue webhook for transfer %s: %w", id, err)
		}
	}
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

func (b *postgresBlockTx) RecordBlockHeader(ctx context.Context, chainID string, height int64, blockHash, parentHash string) error {
	id, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	return b.q.RecordBlockHeader(ctx, sqlcgen.RecordBlockHeaderParams{
		ChainID:    id,
		Height:     height,
		BlockHash:  blockHash,
		ParentHash: parentHash,
	})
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

// InsertTransfer is idempotent against (chain_id, tx_hash, event_index)
// (FR-ING-1): re-processing a block is safe; conflicts report inserted=false.
func (p *Postgres) InsertTransfer(ctx context.Context, t entity.Transfer) (bool, error) {
	var id string
	err := p.db.QueryRowContext(ctx, `
		INSERT INTO transactions (
			chain_id, monitored_account_id, deposit_route_id, asset_id,
			tx_hash, event_index, outer_tx_hash, from_address, to_address,
			memo_type, memo, amount_raw, status, block_height, block_hash, muxed_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (chain_id, tx_hash, event_index) DO NOTHING
		RETURNING id`,
		t.ChainID, t.MonitoredAccountID, toNull(t.DepositRouteID), t.AssetID,
		t.TxHash, t.EventIndex, toNull(t.OuterTxHash), t.From, t.To,
		toNull(t.MemoType), toNull(t.Memo), t.AmountRaw, t.Status,
		toNullI64(t.BlockHeight), toNull(t.BlockHash), toNull(t.MuxedID),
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
// func (p *Postgres) AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
// 	_, err := p.db.ExecContext(ctx, `
// 		UPDATE chain_sync_status
// 		SET last_processed_height = $2,
// 		    last_processed_block_hash = $3,
// 		    sync_status = 'healthy',
// 		    last_error = NULL
// 		WHERE chain_id = $1`, chainID, height, blockHash)
// 	return err
// }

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

// TipHeight implements usecase.ChainTipReader  see that interface's doc
// for why this reads the ingester's own cursor rather than a live RPC call.
func (p *Postgres) TipHeight(ctx context.Context, chainID string) (int64, error) {
	id, err := uuid.Parse(chainID)
	if err != nil {
		return 0, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	height, err := p.queries.ChainTipHeight(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("no chain_sync_status row for chain %s (missing seed row?)", chainID)
	}
	if err != nil {
		return 0, err
	}
	return height, nil
}

func (p *Postgres) BeginConfirmationTx(ctx context.Context) (usecase.ConfirmationTx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &postgresConfirmationTx{tx: tx, q: p.queries.WithTx(tx)}, nil
}

type postgresConfirmationTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

// PollChain implements usecase.ConfirmationTx. Every row PollConfirmations
// returns WAS status='pending' immediately before this statement ran (that's
// the WHERE clause), so status=='confirmed' in the result set IS
// "just confirmed" by construction no race window, see the SQL comment.
func (b *postgresConfirmationTx) PollChain(ctx context.Context, chainID string, tip int64, confirmationsRequired int) ([]string, error) {
	id, err := uuid.Parse(chainID)
	if err != nil {
		return nil, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}

	rows, err := b.q.PollConfirmations(ctx, sqlcgen.PollConfirmationsParams{
		Tip:                   tip,
		ConfirmationsRequired: int32(confirmationsRequired),
		ChainID:               id,
	})
	if err != nil {
		return nil, err
	}

	var justConfirmed []string
	for _, row := range rows {
		if row.Status != "confirmed" {
			continue // recomputed, still below threshold
		}
		justConfirmed = append(justConfirmed, row.ID.String())

		if !row.DepositRouteID.Valid {
			continue
		}
		if err := enqueueTransferWebhook(ctx, b.q, "tx.confirmed", row.ID, row.DepositRouteID); err != nil {
			return nil, fmt.Errorf("enqueue webhook for transfer %s: %w", row.ID, err)
		}
	}
	return justConfirmed, nil
}

// enqueueTransferWebhook inserts one webhook_events row per active endpoint
// for a routed transfer's owning wallet (WHK-1). Reusable across any
// state-change caller sharing the same *sql.Tx the confirmation poller
// today, a future reorg reconciler's tx.failed transition later since it
// re-reads the transfer's current row fresh by id rather than trusting a
// caller-specific query shape. Unrouted transfers and wallets with no
// active endpoints are valid no-ops (ING-6 design), not errors.
func enqueueTransferWebhook(ctx context.Context, q *sqlcgen.Queries, eventType string, transferID uuid.UUID, depositRouteID uuid.NullUUID) error {
	if !depositRouteID.Valid {
		return nil
	}
	walletID, err := q.DepositRouteWalletID(ctx, depositRouteID.UUID)
	if err != nil {
		return fmt.Errorf("resolve wallet for route %s: %w", depositRouteID.UUID, err)
	}
	endpoints, err := q.ActiveEndpointsForDepositRoute(ctx, depositRouteID.UUID)
	if err != nil {
		return err
	}
	if len(endpoints) == 0 {
		return nil
	}

	row, err := q.TransferByID(ctx, transferID)
	if err != nil {
		return fmt.Errorf("resolve transfer %s: %w", transferID, err)
	}
	// Anyone can issue a token called USDC. Until staff approve the asset, telling
	// a customer it was "confirmed" would let them credit a worthless one.
	// SetAssetApproval sends what was held back.
	if !row.AssetVerified {
		return nil
	}

	payload, err := buildTransferWebhookPayload(eventType, row, walletID)
	if err != nil {
		return fmt.Errorf("build payload: %w", err)
	}

	txID := uuid.NullUUID{UUID: transferID, Valid: true}
	for _, endpointID := range endpoints {
		if _, err := q.InsertWebhookEvent(ctx, sqlcgen.InsertWebhookEventParams{
			WebhookEndpointID: endpointID,
			TransactionID:     txID,
			EventType:         eventType,
			Payload:           payload,
		}); err != nil {
			return fmt.Errorf("insert webhook event for endpoint %s: %w", endpointID, err)
		}
	}
	return nil
}

func (b *postgresConfirmationTx) Commit() error   { return b.tx.Commit() }
func (b *postgresConfirmationTx) Rollback() error { return b.tx.Rollback() }

// ---  webhook payload shape ---
type webhookEnvelope struct {
	EventType  string        `json:"event_type"`
	EventID    string        `json:"event_id"`
	OccurredAt string        `json:"occurred_at"`
	Data       webhookTxData `json:"data"`
}

type webhookAsset struct {
	Symbol   string `json:"symbol"`
	Decimals int32  `json:"decimals"`
	// Issuer is null for the chain's own coin. Symbols are not unique; this is.
	Issuer *string `json:"issuer"`
}

type webhookTxData struct {
	TransferID     string       `json:"transfer_id"`
	Chain          string       `json:"chain"`
	TxHash         string       `json:"tx_hash"`
	EventIndex     int32        `json:"event_index"`
	OuterTxHash    *string      `json:"outer_tx_hash"`
	Asset          webhookAsset `json:"asset"`
	AmountRaw      string       `json:"amount_raw"`
	From           string       `json:"from"`
	To             string       `json:"to"`
	MemoType       *string      `json:"memo_type"`
	Memo           *string      `json:"memo"`
	WalletID       string       `json:"wallet_id"`
	DepositRouteID string       `json:"deposit_route_id"`
	BlockHeight    *int64       `json:"block_height"`
	Confirmations  int32        `json:"confirmations"`
}

// buildTxConfirmedPayload assigns event_id ONCE, at enqueue time  it is
// stored in the payload bytes, so retries resend an identical body
// (FR-WHK-2), never a freshly-generated id per delivery attempt.
func buildTransferWebhookPayload(eventType string, row sqlcgen.TransferByIDRow, walletID uuid.UUID) (json.RawMessage, error) {
	env := webhookEnvelope{
		EventType:  eventType,
		EventID:    uuid.NewString(),
		OccurredAt: time.Now().UTC().Format(time.RFC3339),
		Data: webhookTxData{
			TransferID:     row.ID.String(),
			Chain:          row.Chain,
			TxHash:         row.TxHash,
			EventIndex:     row.EventIndex,
			OuterTxHash:    fromNull(row.OuterTxHash),
			Asset:          webhookAsset{Symbol: row.AssetSymbol, Decimals: row.AssetDecimals, Issuer: fromNull(row.AssetIssuer)},
			AmountRaw:      row.AmountRaw,
			From:           row.FromAddress,
			To:             row.ToAddress,
			MemoType:       fromNull(row.MemoType),
			Memo:           fromNull(row.Memo),
			WalletID:       walletID.String(),
			DepositRouteID: row.DepositRouteID.UUID.String(),
			BlockHeight:    fromNullI64(row.BlockHeight),
			Confirmations:  row.Confirmations,
		},
	}
	return json.Marshal(env)
}

func fromNullI64(ni sql.NullInt64) *int64 {
	if !ni.Valid {
		return nil
	}
	v := ni.Int64
	return &v
}

// ActiveChain is a minimal projection for the poller's per-tick chain
// enumeration deliberately not entity.Chain, since populating the rest of
// that struct's fields with zero values here would be misleading to a
// caller who might assume it's fully loaded.
type ActiveChain struct {
	ID                    string
	Name                  string
	ConfirmationsRequired int
}

func (p *Postgres) ActiveChains(ctx context.Context) ([]ActiveChain, error) {
	rows, err := p.queries.ActiveChains(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ActiveChain, len(rows))
	for i, r := range rows {
		out[i] = ActiveChain{
			ID:                    r.ID.String(),
			Name:                  r.Name,
			ConfirmationsRequired: int(r.ConfirmationsRequired),
		}
	}
	return out, nil
}

const systemActorEmail = "system@internal.inlet"

func (p *Postgres) ResolveAsset(ctx context.Context, chainID, symbol string, contractOrIssuer *string, decimals int) (string, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return "", fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	row, err := p.queries.ResolveOrCreateAsset(ctx, sqlcgen.ResolveOrCreateAssetParams{
		ChainID:          cid,
		Symbol:           symbol,
		ContractOrIssuer: toNull(contractOrIssuer),
		Decimals:         int32(decimals),
		Active:           false,
	})
	if err != nil {
		return "", err
	}

	if row.WasInserted {
		// Best-effort, deliberately NOT in the same transaction as the
		// insert above — ResolveAsset is called on the ingest hot path
		// (ING-5's mapBlock), and folding this into the caller's block-
		// processing transaction would mean a slow/failed audit write
		// could stall or roll back real ingestion. A missed audit entry
		// for a rare, already-flagged (active=false) asset is an
		// acceptable tradeoff; a stalled ingester is not.
		p.writeSystemAuditBestEffort(ctx, "asset.auto_provision", "assets", row.ID.String(),
			map[string]any{"chain_id": chainID, "symbol": symbol, "contract_or_issuer": contractOrIssuer})
	}

	return row.ID.String(), nil
}

func (p *Postgres) writeSystemAuditBestEffort(ctx context.Context, action, entityType, entityID string, detail map[string]any) {
	systemID, err := p.queries.AdminByEmail(ctx, systemActorEmail)
	if err != nil {
		p.log.Warn("system audit: could not resolve system actor", "err", err)
		return
	}
	detailJSON, err := json.Marshal(detail)
	if err != nil {
		p.log.Warn("system audit: marshal detail failed", "err", err)
		return
	}
	eid, err := uuid.Parse(entityID)
	if err != nil {
		p.log.Warn("system audit: invalid entity id", "err", err)
		return
	}
	if err := p.queries.InsertAdminAuditLog(ctx, sqlcgen.InsertAdminAuditLogParams{
		AdminUserID: systemID.ID,
		Action:      action,
		EntityType:  sql.NullString{String: entityType, Valid: true},
		EntityID:    uuid.NullUUID{UUID: eid, Valid: true},
		Detail:      detailJSON,
		IpAddress:   pqtype.Inet{}, // system actions have no request IP
	}); err != nil {
		p.log.Warn("system audit: insert failed", "action", action, "entity_id", entityID, "err", err)
	}
}

func (p *Postgres) ChainByName(ctx context.Context, name string) (id string, confirmationsRequired int, err error) {
	row, err := p.queries.ChainByName(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("no active chain named %q", name)
	}
	if err != nil {
		return "", 0, err
	}
	return row.ID.String(), int(row.ConfirmationsRequired), nil
}

func (p *Postgres) MonitoredAccountID(ctx context.Context, chainID, address string) (*string, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return nil, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	id, err := p.queries.ActiveMonitoredAccountID(ctx, sqlcgen.ActiveMonitoredAccountIDParams{
		ChainID: cid,
		Address: address,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // not monitored  skip silently (ING-5)
	}
	if err != nil {
		return nil, err
	}
	s := id.String()
	return &s, nil
}

func (p *Postgres) AdminCredentials(ctx context.Context, email string) (id string, passwordHash *string, active, found bool, err error) {
	row, err := p.queries.AdminByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, false, false, nil
	}
	if err != nil {
		return "", nil, false, false, err
	}
	return row.ID.String(), fromNull(row.PasswordHash), row.Active, true, nil
}

func (p *Postgres) CreateAdminSession(ctx context.Context, adminUserID, tokenHash string, expiresAt time.Time) error {
	id, err := uuid.Parse(adminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin id %q: %w", adminUserID, err)
	}
	_, err = p.queries.CreateAdminSession(ctx, sqlcgen.CreateAdminSessionParams{
		AdminUserID: id, TokenHash: tokenHash, ExpiresAt: expiresAt,
	})
	return err
}

func (p *Postgres) TouchAdminLastLogin(ctx context.Context, adminUserID string) error {
	id, err := uuid.Parse(adminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin id %q: %w", adminUserID, err)
	}
	return p.queries.TouchAdminLastLogin(ctx, id)
}

func (p *Postgres) ValidateAdminSession(ctx context.Context, tokenHash string) (*usecase.AdminIdentity, error) {
	row, err := p.queries.AdminSessionLookup(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &usecase.AdminIdentity{AdminUserID: row.AdminUserID.String(), Role: row.Role}, nil
}

func (p *Postgres) BeginAdminMutationTx(ctx context.Context) (usecase.AdminMutationTx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &postgresAdminMutationTx{tx: tx, q: p.queries.WithTx(tx)}, nil
}

type postgresAdminMutationTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

func (b *postgresAdminMutationTx) CreateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, chainID, address string) (string, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return "", fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}

	id, err := b.q.CreateMonitoredAccount(ctx, sqlcgen.CreateMonitoredAccountParams{ChainID: cid, Address: address})
	if err != nil {
		if isUniqueViolation(err) {
			return "", usecase.ErrDuplicateAddress
		}
		return "", err
	}

	detail, _ := json.Marshal(map[string]string{"chain_id": chainID, "address": address})
	if err := b.writeAudit(ctx, meta, "monitored_account.create", "monitored_accounts", id.String(), detail); err != nil {
		return "", err
	}
	return id.String(), nil
}

func (b *postgresAdminMutationTx) DeactivateMonitoredAccount(ctx context.Context, meta usecase.AdminMutationMeta, accountID string) error {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return usecase.ErrNotFound
	}
	before, err := b.q.GetMonitoredAccountForAudit(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrNotFound
	}
	if err != nil {
		return err
	}

	n, err := b.q.DeactivateMonitoredAccount(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return usecase.ErrNotFound
	}

	detail, _ := json.Marshal(map[string]any{
		"chain_id": before.ChainID.String(),
		"address":  before.Address,
		"before":   map[string]bool{"active": before.Active},
		"after":    map[string]bool{"active": false},
	})
	return b.writeAudit(ctx, meta, "monitored_account.deactivate", "monitored_accounts", accountID, detail)
}

func (b *postgresAdminMutationTx) writeAudit(ctx context.Context, meta usecase.AdminMutationMeta, action, entityType, entityID string, detail []byte) error {
	adminID, err := uuid.Parse(meta.AdminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin user id %q: %w", meta.AdminUserID, err)
	}
	eid, err := uuid.Parse(entityID)
	if err != nil {
		return fmt.Errorf("invalid entity id %q: %w", entityID, err)
	}

	var ip pqtype.Inet
	if host, _, splitErr := net.SplitHostPort(meta.IPAddress); splitErr == nil {
		if parsed := net.ParseIP(host); parsed != nil {
			ip = pqtype.Inet{IPNet: net.IPNet{IP: parsed, Mask: net.CIDRMask(len(parsed)*8, len(parsed)*8)}, Valid: true}
		}
	}

	return b.q.InsertAdminAuditLog(ctx, sqlcgen.InsertAdminAuditLogParams{
		AdminUserID: adminID,
		Action:      action,
		EntityType:  sql.NullString{String: entityType, Valid: true},
		EntityID:    uuid.NullUUID{UUID: eid, Valid: true},
		Detail:      detail,
		IpAddress:   ip,
	})
}

func (b *postgresAdminMutationTx) Commit() error   { return b.tx.Commit() }
func (b *postgresAdminMutationTx) Rollback() error { return b.tx.Rollback() }

func isCheckViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23514"
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23503"
}

func (p *Postgres) APIKeyLookup(ctx context.Context, keyHash string) (userID, environment string, found bool, err error) {
	row, err := p.queries.APIKeyLookup(ctx, keyHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return row.UserID.String(), row.Environment, true, nil
}

func (p *Postgres) CreateWallet(ctx context.Context, userID, environment string, label *string) (entity.Wallet, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return entity.Wallet{}, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	row, err := p.queries.CreateWallet(ctx, sqlcgen.CreateWalletParams{
		UserID: uid, Environment: environment, Label: toNull(label),
	})
	if err != nil {
		return entity.Wallet{}, err
	}
	return entity.Wallet{
		ID: row.ID.String(), UserID: row.UserID.String(), Environment: row.Environment,
		Label: fromNull(row.Label), CreatedAt: row.CreatedAt,
	}, nil
}

func (p *Postgres) GetWalletForUser(ctx context.Context, walletID, userID, environment string) (*entity.Wallet, error) {
	wid, err := uuid.Parse(walletID)
	if err != nil {
		return nil, nil
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	row, err := p.queries.GetWalletForUser(ctx, sqlcgen.GetWalletForUserParams{
		ID: wid, UserID: uid, Environment: environment,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	w := entity.Wallet{
		ID: row.ID.String(), UserID: row.UserID.String(), Environment: row.Environment,
		Label: fromNull(row.Label), CreatedAt: row.CreatedAt,
	}
	return &w, nil
}

var (
	ErrWalletNotFound       = errors.New("wallet not found")
	ErrChainNotFound        = errors.New("chain not found")
	ErrNoActiveAccount      = errors.New("no active monitored account for chain")
	ErrMemoAllocationFailed = errors.New("could not allocate a deposit route after multiple attempts")
	ErrMemoNotSupported     = errors.New("chain does not support memos")
	ErrRouteNotFound        = errors.New("deposit route not found")
)

const maxDepositRouteAttempts = 5

func (p *Postgres) CreateDepositRoute(ctx context.Context, walletID, userID, environment, chainName string) (entity.DepositRoute, error) {
	wallet, err := p.GetWalletForUser(ctx, walletID, userID, environment)
	if err != nil {
		return entity.DepositRoute{}, err
	}
	if wallet == nil {
		return entity.DepositRoute{}, ErrWalletNotFound
	}

	chain, err := p.queries.ChainByName(ctx, chainName)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.DepositRoute{}, ErrChainNotFound
	}
	if err != nil {
		return entity.DepositRoute{}, err
	}

	chainInfo, err := p.queries.ChainByID(ctx, chain.ID)
	if err != nil {
		return entity.DepositRoute{}, err
	}

	account, err := p.queries.ActiveMonitoredAccountForChain(ctx, chain.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.DepositRoute{}, ErrNoActiveAccount
	}
	if err != nil {
		return entity.DepositRoute{}, err
	}

	walletUUID, err := uuid.Parse(wallet.ID)
	if err != nil {
		return entity.DepositRoute{}, fmt.Errorf("invalid wallet id %q: %w", wallet.ID, err)
	}

	for attempt := 0; attempt < maxDepositRouteAttempts; attempt++ {
		res, err := p.tryCreateDepositRoute(ctx, account.ID, chain.ID, walletUUID, chainInfo.SupportsMemo)
		if err == nil {
			return entity.DepositRoute{
				ID: res.ID, MonitoredAccountID: account.ID.String(), ChainID: chain.ID.String(),
				WalletID: wallet.ID, Address: account.Address,
				MemoType: res.MemoType, Memo: res.Memo, Active: true,
			}, nil
		}
		if isCheckViolation(err) {
			return entity.DepositRoute{}, ErrMemoNotSupported
		}
		if !isUniqueViolation(err) {
			return entity.DepositRoute{}, err
		}
	}
	return entity.DepositRoute{}, ErrMemoAllocationFailed
}

type routeAttemptResult struct {
	ID       string
	MemoType *string
	Memo     *string
}

// tryCreateDepositRoute allocates a memo route on chains that support memos. The
// monitored account is shared between customers there, so a whole-account route
// would claim every other customer's missing- or wrong-memo deposit instead of
// leaving it unrouted for reconciliation (FR-ING-2). Only chains without memos
// use the whole-account slot.
func (p *Postgres) tryCreateDepositRoute(ctx context.Context, accountID, chainID, walletID uuid.UUID, supportsMemo bool) (routeAttemptResult, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return routeAttemptResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := p.queries.WithTx(tx)

	// Serialize route creation for THIS account only  closes the race the
	// hammer test found. Blocks here until any other in-flight route
	// creation for the same account commits or rolls back.
	if err := q.LockAccountForRouteCreation(ctx, accountID.String()); err != nil {
		return routeAttemptResult{}, err
	}

	var res routeAttemptResult
	if !supportsMemo {
		taken, err := q.HasWholeAccountRoute(ctx, accountID)
		if err != nil {
			return routeAttemptResult{}, err
		}
		if taken {
			return routeAttemptResult{}, ErrMemoNotSupported
		}
		row, err := q.InsertWholeAccountRoute(ctx, sqlcgen.InsertWholeAccountRouteParams{
			MonitoredAccountID: accountID, ChainID: chainID, WalletID: walletID,
		})
		if err != nil {
			return routeAttemptResult{}, err
		}
		res = routeAttemptResult{ID: row.ID.String(), MemoType: fromNull(row.MemoType), Memo: fromNull(row.Memo)}
	} else {
		maxMemo, err := q.NextIDMemo(ctx, accountID)
		if err != nil {
			return routeAttemptResult{}, err
		}
		nextMemo := strconv.FormatInt(maxMemo+1, 10)
		row, err := q.InsertMemoRoute(ctx, sqlcgen.InsertMemoRouteParams{
			MonitoredAccountID: accountID, ChainID: chainID, WalletID: walletID,
			Memo: sql.NullString{String: nextMemo, Valid: true},
		})
		if err != nil {
			return routeAttemptResult{}, err
		}
		res = routeAttemptResult{ID: row.ID.String(), MemoType: fromNull(row.MemoType), Memo: fromNull(row.Memo)}
	}

	if err := tx.Commit(); err != nil {
		return routeAttemptResult{}, err
	}
	return res, nil
}

// GetDepositRoute returns ErrRouteNotFound for another customer's route too.
func (p *Postgres) GetDepositRoute(ctx context.Context, routeID, userID, environment string) (entity.DepositRoute, error) {
	rid, err := uuid.Parse(routeID)
	if err != nil {
		return entity.DepositRoute{}, ErrRouteNotFound
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return entity.DepositRoute{}, fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	row, err := p.queries.DepositRouteForUser(ctx, sqlcgen.DepositRouteForUserParams{ID: rid, UserID: uid, Environment: environment})
	if errors.Is(err, sql.ErrNoRows) {
		return entity.DepositRoute{}, ErrRouteNotFound
	}
	if err != nil {
		return entity.DepositRoute{}, err
	}
	route := entity.DepositRoute{
		ID: row.ID.String(), MonitoredAccountID: row.MonitoredAccountID.String(), ChainID: row.ChainID.String(),
		WalletID: row.WalletID.String(), Address: row.Address, Active: row.Active,
	}
	if row.MemoType.Valid {
		route.MemoType = &row.MemoType.String
	}
	if row.Memo.Valid {
		route.Memo = &row.Memo.String
	}
	return route, nil
}

func (p *Postgres) DeactivateDepositRoute(ctx context.Context, routeID, userID string) error {
	rid, err := uuid.Parse(routeID)
	if err != nil {
		return ErrRouteNotFound
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	n, err := p.queries.DeactivateDepositRouteForUser(ctx, sqlcgen.DeactivateDepositRouteForUserParams{ID: rid, UserID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRouteNotFound
	}
	return nil
}

// internal/repo/postgres.go

func (p *Postgres) ListTransfersForCustomer(ctx context.Context, filter entity.ListTransfersFilter) ([]entity.CustomerTransfer, error) {
	userUUID, err := uuid.Parse(filter.UserID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id %q: %w", filter.UserID, err)
	}
	walletUUID, err := toNullUUID(filter.WalletID)
	if err != nil {
		return nil, fmt.Errorf("invalid wallet_id filter: %w", err)
	}
	params := sqlcgen.ListTransfersForCustomerParams{
		UserID:      userUUID,
		Environment: filter.Environment,
		WalletID:    walletUUID,
		Status:      toNull(filter.Status),
		Memo:        toNull(filter.Memo),
		OffsetCount: filter.Offset,
		LimitCount:  filter.Limit,
	}

	rows, err := p.queries.ListTransfersForCustomer(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("db list transfers for customer: %w", err)
	}

	transfers := make([]entity.CustomerTransfer, len(rows))
	for i, row := range rows {
		transfers[i] = mapListRowToCustomerTransfer(row)
	}

	return transfers, nil
}

func (p *Postgres) GetTransferForCustomer(ctx context.Context, transferID, userID, environment string) (*entity.CustomerTransfer, error) {
	tUUID, err := uuid.Parse(transferID)
	if err != nil {
		return nil, fmt.Errorf("invalid transfer_id %q: %w", transferID, err)
	}
	uUUID, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id %q: %w", userID, err)
	}
	row, err := p.queries.GetTransferForCustomer(ctx, sqlcgen.GetTransferForCustomerParams{
		TransferID: tUUID, UserID: uUUID, Environment: environment,
	})

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // Return nil so HTTP layer can respond with 404
	}
	if err != nil {
		return nil, fmt.Errorf("db get transfer for customer: %w", err)
	}

	t := mapGetRowToCustomerTransfer(row)
	return &t, nil
}

func mapListRowToCustomerTransfer(row sqlcgen.ListTransfersForCustomerRow) entity.CustomerTransfer {
	t := entity.CustomerTransfer{
		ID:                 row.ID.String(),
		Chain:              row.Chain,
		MonitoredAccountID: row.MonitoredAccountID.String(),
		AssetID:            row.AssetID.String(),
		AssetSymbol:        row.AssetSymbol,
		AssetDecimals:      int(row.AssetDecimals),
		AssetIssuer:        fromNull(row.AssetIssuer),
		AssetVerified:      row.AssetVerified,
		TxHash:             row.TxHash,
		EventIndex:         int(row.EventIndex),
		From:               row.FromAddress,
		To:                 row.ToAddress,
		AmountRaw:          row.AmountRaw,
		Status:             row.Status,
		Confirmations:      int(row.Confirmations),
		CreatedAt:          row.CreatedAt,
	}

	if row.DepositRouteID.Valid {
		s := row.DepositRouteID.UUID.String()
		t.DepositRouteID = &s
	}
	if row.OuterTxHash.Valid {
		t.OuterTxHash = &row.OuterTxHash.String
	}
	if row.MemoType.Valid {
		t.MemoType = &row.MemoType.String
	}
	if row.Memo.Valid {
		t.Memo = &row.Memo.String
	}
	if row.BlockHeight.Valid {
		t.BlockHeight = &row.BlockHeight.Int64
	}
	if row.BlockHash.Valid {
		t.BlockHash = &row.BlockHash.String
	}

	return t
}

func mapGetRowToCustomerTransfer(row sqlcgen.GetTransferForCustomerRow) entity.CustomerTransfer {
	t := entity.CustomerTransfer{
		ID:                 row.ID.String(),
		Chain:              row.Chain,
		MonitoredAccountID: row.MonitoredAccountID.String(),
		AssetID:            row.AssetID.String(),
		AssetSymbol:        row.AssetSymbol,
		AssetDecimals:      int(row.AssetDecimals),
		AssetIssuer:        fromNull(row.AssetIssuer),
		AssetVerified:      row.AssetVerified,
		TxHash:             row.TxHash,
		EventIndex:         int(row.EventIndex),
		From:               row.FromAddress,
		To:                 row.ToAddress,
		AmountRaw:          row.AmountRaw,
		Status:             row.Status,
		Confirmations:      int(row.Confirmations),
		CreatedAt:          row.CreatedAt,
	}

	if row.DepositRouteID.Valid {
		s := row.DepositRouteID.UUID.String()
		t.DepositRouteID = &s
	}
	if row.OuterTxHash.Valid {
		t.OuterTxHash = &row.OuterTxHash.String
	}
	if row.MemoType.Valid {
		t.MemoType = &row.MemoType.String
	}
	if row.Memo.Valid {
		t.Memo = &row.Memo.String
	}
	if row.BlockHeight.Valid {
		t.BlockHeight = &row.BlockHeight.Int64
	}
	if row.BlockHash.Valid {
		t.BlockHash = &row.BlockHash.String
	}

	return t
}

func (b *postgresAdminMutationTx) CreateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, userID, environment string) (string, string, error) {
	if environment != "sandbox" && environment != "production" {
		return "", "", usecase.ErrInvalidEnvironment
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return "", "", usecase.ErrUserNotFound // malformed id treated as not-found, no leak
	}

	raw, err := generateRawAPIKey(environment)
	if err != nil {
		return "", "", err
	}
	hash := hashAPIKey(raw)

	id, err := b.q.InsertAPIKey(ctx, sqlcgen.InsertAPIKeyParams{
		UserID: uid, KeyHash: hash, Environment: environment,
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return "", "", usecase.ErrUserNotFound
		}
		return "", "", err
	}

	// Audit detail excludes BOTH the raw key and its hash. A hash is still
	// sensitive — it's the exact value the auth lookup matches against, so
	// logging it anywhere would defeat half the point of hashing it in the
	// first place (FR-TEN-2). Only who/what/when is recorded.
	detail, _ := json.Marshal(map[string]string{"user_id": userID, "environment": environment})
	if err := b.writeAudit(ctx, meta, "api_key.create", "api_keys", id.String(), detail); err != nil {
		return "", "", err
	}

	return raw, id.String(), nil
}

func (b *postgresAdminMutationTx) DeactivateAPIKey(ctx context.Context, meta usecase.AdminMutationMeta, keyID string) error {
	id, err := uuid.Parse(keyID)
	if err != nil {
		return usecase.ErrNotFound
	}
	before, err := b.q.GetAPIKeyForAudit(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrNotFound
	}
	if err != nil {
		return err
	}

	n, err := b.q.DeactivateAPIKey(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return usecase.ErrNotFound
	}

	detail, _ := json.Marshal(map[string]any{
		"user_id":     before.UserID.String(),
		"environment": before.Environment,
		"before":      map[string]bool{"active": before.Active},
		"after":       map[string]bool{"active": false},
	})
	return b.writeAudit(ctx, meta, "api_key.deactivate", "api_keys", keyID, detail)
}

func (p *Postgres) BeginWebhookDispatchTx(ctx context.Context) (usecase.WebhookDispatchTx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &postgresWebhookDispatchTx{tx: tx, q: p.queries.WithTx(tx), httpClient: p.httpClient}, nil
}

type postgresWebhookDispatchTx struct {
	tx         *sql.Tx
	q          *sqlcgen.Queries
	httpClient *http.Client
}

func (b *postgresWebhookDispatchTx) ClaimAndDeliver(ctx context.Context) (usecase.DispatchResult, error) {
	row, err := b.q.ClaimDueWebhook(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.DispatchNone, nil
	}
	if err != nil {
		return usecase.DispatchNone, err
	}

	if u, parseErr := url.Parse(row.Url); parseErr != nil || u.Scheme != "https" {
		return b.markPolicyBlocked(ctx, row.ID, "non-HTTPS destination URL")
	}

	ts := time.Now().Unix()
	sig := usecase.SignatureHeader(row.SigningSecret, ts, row.Payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, row.Url, bytes.NewReader(row.Payload))
	if err != nil {
		return usecase.DispatchNone, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inlet-Signature", sig)

	resp, err := b.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, errWebhookPolicyBlocked) {
			return b.markPolicyBlocked(ctx, row.ID, err.Error())
		}
		return b.recordFailureOrRetry(ctx, row.ID, row.RetryCount, err.Error())
	}
	defer drainCapped(resp.Body)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := b.q.MarkWebhookDelivered(ctx, row.ID); err != nil {
			return usecase.DispatchNone, err
		}
		return usecase.DispatchDelivered, nil
	}
	return b.recordFailureOrRetry(ctx, row.ID, row.RetryCount, fmt.Sprintf("HTTP %d", resp.StatusCode))
}

// markPolicyBlocked skips the normal backoff schedule entirely — a policy
// rejection (non-HTTPS, private/reserved IP) can never succeed on retry,
// so retrying it would only waste time and delay the operator seeing why.
func (b *postgresWebhookDispatchTx) markPolicyBlocked(ctx context.Context, id uuid.UUID, reason string) (usecase.DispatchResult, error) {
	if err := b.q.MarkWebhookFailed(ctx, sqlcgen.MarkWebhookFailedParams{
		ID: id, FailureReason: sql.NullString{String: reason, Valid: true},
	}); err != nil {
		return usecase.DispatchNone, err
	}
	return usecase.DispatchFailedTerminal, nil
}

func (b *postgresWebhookDispatchTx) recordFailureOrRetry(ctx context.Context, id uuid.UUID, retryCount int32, reason string) (usecase.DispatchResult, error) {
	delay, terminal := usecase.NextRetry(int(retryCount))
	if terminal {
		var failureReason sql.NullString
		if reason != "" {
			failureReason = sql.NullString{String: reason, Valid: true}
		}

		if err := b.q.MarkWebhookFailed(ctx, sqlcgen.MarkWebhookFailedParams{
			ID:            id,
			FailureReason: failureReason,
		}); err != nil {
			return usecase.DispatchNone, err
		}
		return usecase.DispatchFailedTerminal, nil
	}

	nextAt := time.Now().Add(delay)
	if err := b.q.MarkWebhookRetry(ctx, sqlcgen.MarkWebhookRetryParams{
		ID:          id,
		NextRetryAt: sql.NullTime{Time: nextAt, Valid: true},
	}); err != nil {
		return usecase.DispatchNone, err
	}
	return usecase.DispatchRetried, nil
}

func (b *postgresWebhookDispatchTx) Commit() error   { return b.tx.Commit() }
func (b *postgresWebhookDispatchTx) Rollback() error { return b.tx.Rollback() }

var (
	ErrInvalidWebhookURL       = errors.New("webhook url must be https")
	ErrWebhookEndpointNotFound = errors.New("webhook endpoint not found")
)

func (p *Postgres) CreateWebhookEndpoint(ctx context.Context, userID, environment, rawURL string) (entity.WebhookEndpoint, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		// Early, user-facing rejection at creation time delivery-time
		// SSRF enforcement (WHK-2's transport) still applies regardless,
		// this just avoids silently queuing something that can never
		// succeed and giving the customer a confusing later failure.
		return entity.WebhookEndpoint{}, "", ErrInvalidWebhookURL
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return entity.WebhookEndpoint{}, "", fmt.Errorf("invalid user id %q: %w", userID, err)
	}

	secret, err := generateWebhookSigningSecret()
	if err != nil {
		return entity.WebhookEndpoint{}, "", err
	}

	row, err := p.queries.InsertWebhookEndpoint(ctx, sqlcgen.InsertWebhookEndpointParams{
		UserID: uid, Url: rawURL, SigningSecret: secret, Environment: environment,
	})
	if err != nil {
		return entity.WebhookEndpoint{}, "", err
	}

	return entity.WebhookEndpoint{
		ID: row.ID.String(), UserID: userID, URL: row.Url,
		Environment: row.Environment, Active: row.Active,
	}, secret, nil
}

func (p *Postgres) DeactivateWebhookEndpoint(ctx context.Context, endpointID, userID string) error {
	eid, err := uuid.Parse(endpointID)
	if err != nil {
		return ErrWebhookEndpointNotFound // reuse existing not-found sentinel family; malformed id, no leak
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("invalid user id %q: %w", userID, err)
	}
	n, err := p.queries.DeactivateWebhookEndpointForUser(ctx, sqlcgen.DeactivateWebhookEndpointForUserParams{ID: eid, UserID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrWebhookEndpointNotFound
	}
	return nil
}

func (p *Postgres) ActiveEndpointsForDepositRoute(ctx context.Context, routeID string) ([]string, error) {
	rid, err := uuid.Parse(routeID)
	if err != nil {
		return nil, fmt.Errorf("invalid route id %q: %w", routeID, err)
	}
	ids, err := p.queries.ActiveEndpointsForDepositRoute(ctx, rid)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out, nil
}

func (b *postgresAdminMutationTx) CreateStaff(ctx context.Context, meta usecase.AdminMutationMeta, email, displayName string, role usecase.AdminRole) (string, string, error) {
	rawPassword, err := generateStaffPassword()
	if err != nil {
		return "", "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", "", err
	}

	id, err := b.q.InsertAdminUser(ctx, sqlcgen.InsertAdminUserParams{
		Email:        email,
		DisplayName:  sql.NullString{String: displayName, Valid: displayName != ""},
		Role:         string(role),
		PasswordHash: sql.NullString{String: string(hash), Valid: true},
	})
	if err != nil {
		if isUniqueViolation(err) {
			return "", "", usecase.ErrDuplicateEmail
		}
		return "", "", err
	}

	detail, _ := json.Marshal(map[string]string{"email": email, "role": string(role)})
	if err := b.writeAudit(ctx, meta, "staff.create", "admin_users", id.String(), detail); err != nil {
		return "", "", err
	}
	return id.String(), rawPassword, nil
}

func (b *postgresAdminMutationTx) DeactivateStaff(ctx context.Context, meta usecase.AdminMutationMeta, staffID string) error {
	id, err := uuid.Parse(staffID)
	if err != nil {
		return usecase.ErrNotFound
	}
	before, err := b.q.GetAdminUserForAudit(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrNotFound
	}
	if err != nil {
		return err
	}

	n, err := b.q.DeactivateAdminUser(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return usecase.ErrNotFound
	}

	detail, _ := json.Marshal(map[string]any{
		"email":  before.Email,
		"role":   before.Role,
		"before": map[string]bool{"active": before.Active},
		"after":  map[string]bool{"active": false},
	})
	return b.writeAudit(ctx, meta, "staff.deactivate", "admin_users", staffID, detail)
}

func (b *postgresAdminMutationTx) OpenReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, transactionID string) (string, error) {
	tid, err := uuid.Parse(transactionID)
	if err != nil {
		return "", fmt.Errorf("invalid transaction id %q: %w", transactionID, err)
	}

	var depositRouteID sql.NullString
	if err := b.tx.QueryRowContext(ctx, `SELECT deposit_route_id FROM transactions WHERE id = $1`, tid).Scan(&depositRouteID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("transaction not found")
		}
		return "", err
	}
	if depositRouteID.Valid {
		return "", usecase.ErrTransferAlreadyRouted
	}

	row, err := b.q.OpenReconciliationCase(ctx, tid)
	if err != nil {
		if isUniqueViolation(err) {
			return "", usecase.ErrDuplicateCase
		}
		return "", err
	}

	detail, _ := json.Marshal(map[string]string{"transaction_id": transactionID})
	if err := b.writeAudit(ctx, meta, "reconciliation_case.open", "reconciliation_cases", row.ID.String(), detail); err != nil {
		return "", err
	}
	return row.ID.String(), nil
}

func (b *postgresAdminMutationTx) getCaseForUpdate(ctx context.Context, caseID string) (sqlcgen.GetReconciliationCaseForUpdateRow, error) {
	cid, err := uuid.Parse(caseID)
	if err != nil {
		return sqlcgen.GetReconciliationCaseForUpdateRow{}, usecase.ErrCaseNotFound
	}
	row, err := b.q.GetReconciliationCaseForUpdate(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return sqlcgen.GetReconciliationCaseForUpdateRow{}, usecase.ErrCaseNotFound
	}
	return row, err
}

func (b *postgresAdminMutationTx) AssignReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, assigneeAdminID string) error {
	c, err := b.getCaseForUpdate(ctx, caseID)
	if err != nil {
		return err
	}
	if c.Status == "resolved" || c.Status == "written_off" {
		return usecase.ErrCaseAlreadyTerminal
	}
	assigneeID, err := uuid.Parse(assigneeAdminID)
	if err != nil {
		return fmt.Errorf("invalid assignee id %q: %w", assigneeAdminID, err)
	}
	if err := b.q.AssignReconciliationCase(ctx, sqlcgen.AssignReconciliationCaseParams{ID: c.ID, AssignedAdminID: uuid.NullUUID{UUID: assigneeID, Valid: true}}); err != nil {
		return err
	}

	detail, _ := json.Marshal(map[string]string{"before_status": c.Status, "assigned_admin_id": assigneeAdminID})
	return b.writeAudit(ctx, meta, "reconciliation_case.assign", "reconciliation_cases", caseID, detail)
}

func (b *postgresAdminMutationTx) ResolveReconciliationCaseByRouting(ctx context.Context, meta usecase.AdminMutationMeta, caseID, depositRouteID string) error {
	c, err := b.getCaseForUpdate(ctx, caseID)
	if err != nil {
		return err
	}
	if c.Status == "resolved" || c.Status == "written_off" {
		return usecase.ErrCaseAlreadyTerminal
	}
	if c.DepositRouteID.Valid {
		return usecase.ErrTransferAlreadyRouted
	}

	routeID, err := uuid.Parse(depositRouteID)
	if err != nil {
		return fmt.Errorf("invalid deposit route id %q: %w", depositRouteID, err)
	}
	matches, err := b.q.DepositRouteBelongsToAccount(ctx, sqlcgen.DepositRouteBelongsToAccountParams{ID: routeID, MonitoredAccountID: c.MonitoredAccountID})
	if err != nil {
		return err
	}
	if !matches {
		return usecase.ErrInvalidDepositRoute
	}

	n, err := b.q.RouteTransactionForReconciliation(ctx, sqlcgen.RouteTransactionForReconciliationParams{ID: c.TransactionID, DepositRouteID: uuid.NullUUID{UUID: routeID, Valid: true}})
	if err != nil {
		return err
	}
	if n == 0 {
		return usecase.ErrTransferAlreadyRouted
	}

	// A transfer that confirmed while unrouted was never announced to anyone.
	// Read its status after the UPDATE above took the row lock: if it is still
	// pending, the poller will see the new route and enqueue it instead.
	transfer, err := b.q.TransferByID(ctx, c.TransactionID)
	if err != nil {
		return err
	}
	if transfer.Status == "confirmed" {
		if err := enqueueTransferWebhook(ctx, b.q, "tx.confirmed", c.TransactionID, uuid.NullUUID{UUID: routeID, Valid: true}); err != nil {
			return fmt.Errorf("enqueue webhook for transfer %s: %w", c.TransactionID, err)
		}
	}

	adminID, err := uuid.Parse(meta.AdminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin id %q: %w", meta.AdminUserID, err)
	}
	if err := b.q.ResolveReconciliationCase(ctx, sqlcgen.ResolveReconciliationCaseParams{ID: c.ID, ResolvedByAdminID: uuid.NullUUID{UUID: adminID, Valid: true}}); err != nil {
		return err
	}

	detail, _ := json.Marshal(map[string]string{"before_status": c.Status, "transaction_id": c.TransactionID.String(), "deposit_route_id": depositRouteID})
	return b.writeAudit(ctx, meta, "reconciliation_case.resolve_by_routing", "reconciliation_cases", caseID, detail)
}

func (b *postgresAdminMutationTx) WriteOffReconciliationCase(ctx context.Context, meta usecase.AdminMutationMeta, caseID, note string) error {
	if note == "" {
		return usecase.ErrWriteOffNoteRequired
	}
	c, err := b.getCaseForUpdate(ctx, caseID)
	if err != nil {
		return err
	}
	if c.Status == "resolved" || c.Status == "written_off" {
		return usecase.ErrCaseAlreadyTerminal
	}

	adminID, err := uuid.Parse(meta.AdminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin id %q: %w", meta.AdminUserID, err)
	}
	if err := b.q.WriteOffReconciliationCase(ctx, sqlcgen.WriteOffReconciliationCaseParams{
		ID: c.ID, ResolutionNote: sql.NullString{String: note, Valid: true}, ResolvedByAdminID: uuid.NullUUID{UUID: adminID, Valid: true},
	}); err != nil {
		return err
	}

	// transaction_id / deposit_route_id are deliberately untouched — the
	// transfer stays unrouted forever, provable via this case's own
	// note + resolver + timestamp.
	detail, _ := json.Marshal(map[string]string{"before_status": c.Status, "note": note})
	return b.writeAudit(ctx, meta, "reconciliation_case.write_off", "reconciliation_cases", caseID, detail)
}

func (p *Postgres) ListReconciliationQueue(ctx context.Context) ([]entity.ReconciliationQueueItem, error) {
	rows, err := p.queries.ListReconciliationQueue(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]entity.ReconciliationQueueItem, len(rows))
	for i, r := range rows {
		items[i] = entity.ReconciliationQueueItem{
			TransactionID: r.TransactionID.String(), Chain: r.Chain, Address: r.Address,
			TxHash: r.TxHash, EventIndex: int(r.EventIndex),
			MemoType: fromNull(r.MemoType), Memo: fromNull(r.Memo), MuxedID: fromNull(r.MuxedID),
			Symbol: r.Symbol, AssetDecimals: int(r.AssetDecimals), AssetIssuer: fromNull(r.AssetIssuer),
			AssetVerified: r.AssetVerified, From: r.FromAddress,
			AmountRaw: r.AmountRaw, CreatedAt: r.CreatedAt, AgeSeconds: int(r.AgeSeconds),
		}
		if r.CaseID.Valid {
			s := r.CaseID.UUID.String()
			items[i].CaseID = &s
		}
		items[i].CaseStatus = fromNull(r.CaseStatus)
		if r.AssignedAdminID.Valid {
			s := r.AssignedAdminID.UUID.String()
			items[i].AssignedAdminID = &s
		}
	}
	return items, nil
}

const (
	syncStatusHealthy = "healthy"
	syncStatusHalted  = "halted"
)

func (b *postgresAdminMutationTx) HaltChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return usecase.ErrHaltReasonRequired
	}
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return usecase.ErrChainNotFound
	}
	before, err := b.q.GetChainSyncForUpdate(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrChainNotFound
	}
	if err != nil {
		return err
	}
	if before.SyncStatus == syncStatusHalted {
		return usecase.ErrChainAlreadyHalted
	}
	if err := b.q.SetChainSyncStatus(ctx, sqlcgen.SetChainSyncStatusParams{
		ChainID:    cid,
		SyncStatus: syncStatusHalted,
		LastError:  sql.NullString{String: "halted by admin: " + reason, Valid: true},
	}); err != nil {
		return err
	}
	detail, _ := json.Marshal(map[string]any{
		"reason": reason,
		"before": map[string]any{"sync_status": before.SyncStatus, "last_error": fromNull(before.LastError)},
		"after":  map[string]any{"sync_status": syncStatusHalted},
	})
	return b.writeAudit(ctx, meta, "chain.halt", "chain_sync_status", chainID, detail)
}

func (b *postgresAdminMutationTx) ResumeChain(ctx context.Context, meta usecase.AdminMutationMeta, chainID string) error {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return usecase.ErrChainNotFound
	}
	before, err := b.q.GetChainSyncForUpdate(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrChainNotFound
	}
	if err != nil {
		return err
	}
	if before.SyncStatus != syncStatusHalted {
		return usecase.ErrChainNotHalted
	}
	if err := b.q.SetChainSyncStatus(ctx, sqlcgen.SetChainSyncStatusParams{
		ChainID: cid, SyncStatus: syncStatusHealthy, LastError: sql.NullString{},
	}); err != nil {
		return err
	}
	detail, _ := json.Marshal(map[string]any{
		"before": map[string]any{"sync_status": before.SyncStatus, "last_error": fromNull(before.LastError)},
		"after":  map[string]any{"sync_status": syncStatusHealthy},
	})
	return b.writeAudit(ctx, meta, "chain.resume", "chain_sync_status", chainID, detail)
}

func (p *Postgres) ChainSyncState(ctx context.Context, chainID string) (string, int64, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return "", 0, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	row, err := p.queries.ChainSyncState(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("no chain_sync_status row for chain %s", chainID)
	}
	if err != nil {
		return "", 0, err
	}
	return row.SyncStatus, row.LastProcessedHeight, nil
}

// InitCursor sets the starting height of a chain that has never processed a
// block. It reports false, changing nothing, once the chain has a cursor.
func (p *Postgres) InitCursor(ctx context.Context, chainID string, height int64) (bool, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return false, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	n, err := p.queries.InitCursor(ctx, sqlcgen.InitCursorParams{ChainID: cid, LastProcessedHeight: height})
	return n > 0, err
}

func (p *Postgres) RecordSyncError(ctx context.Context, chainID, message string) error {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	if len(message) > 2000 {
		message = message[:2000]
	}
	return p.queries.RecordChainSyncError(ctx, sqlcgen.RecordChainSyncErrorParams{ChainID: cid, LastError: message})
}

func (p *Postgres) ListChainHealth(ctx context.Context) ([]entity.ChainHealth, error) {
	rows, err := p.queries.ListChainHealth(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]entity.ChainHealth, len(rows))
	for i, r := range rows {
		out[i] = entity.ChainHealth{
			ChainID: r.ChainID.String(), Name: r.Name, Active: r.Active,
			LastProcessedHeight: r.LastProcessedHeight, LastProcessedBlockHash: fromNull(r.LastProcessedBlockHash),
			SyncStatus: r.SyncStatus, LastError: fromNull(r.LastError),
			CursorAgeSeconds: r.CursorAgeSeconds,
			PendingTransfers: r.PendingTransfers, UnroutedTransfers: r.UnroutedTransfers,
		}
	}
	return out, nil
}

func (p *Postgres) ListWebhookHealth(ctx context.Context) ([]entity.WebhookEndpointHealth, error) {
	rows, err := p.queries.ListWebhookHealth(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]entity.WebhookEndpointHealth, len(rows))
	for i, r := range rows {
		h := entity.WebhookEndpointHealth{
			EndpointID: r.EndpointID.String(),
			OwnerEmail: r.OwnerEmail,
			URL:        r.Url,
			Active:     r.Active,
			Pending:    r.Pending,
			Failed:     r.Failed,
			Delivered:  r.Delivered,
		}
		if r.HasOldestPending {
			t := r.OldestPendingAt
			age := r.OldestPendingAgeSeconds
			h.OldestPendingAt, h.OldestPendingAgeSeconds = &t, &age
		}
		out[i] = h
	}
	return out, nil
}

func (p *Postgres) ChainSyncCursor(ctx context.Context, chainID string) (string, int64, string, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return "", 0, "", fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	row, err := p.queries.ChainSyncCursor(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, "", fmt.Errorf("no chain_sync_status row for chain %s", chainID)
	}
	if err != nil {
		return "", 0, "", err
	}
	return row.SyncStatus, row.LastProcessedHeight, row.LastProcessedBlockHash, nil
}

func (p *Postgres) BlockHeaderAtHeight(ctx context.Context, chainID string, height int64) (string, string, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return "", "", fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	row, err := p.queries.BlockHeaderAtHeight(ctx, sqlcgen.BlockHeaderAtHeightParams{
		ChainID: cid,
		Height:  height,
	})
	if err != nil {
		return "", "", err
	}
	return row.BlockHash, row.ParentHash, nil
}

func (p *Postgres) OrphanTransfersByBlockHash(ctx context.Context, chainID string, blockHash string) (int64, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return 0, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	return p.queries.OrphanTransfersByBlockHash(ctx, sqlcgen.OrphanTransfersByBlockHashParams{
		ChainID:   cid,
		BlockHash: nullIfEmpty(blockHash),
	})
}

func (p *Postgres) RewindCursor(ctx context.Context, chainID string, height int64, blockHash string) error {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	_, err = p.queries.RewindCursor(ctx, sqlcgen.RewindCursorParams{
		ChainID:                cid,
		LastProcessedHeight:    height,
		LastProcessedBlockHash: nullIfEmpty(blockHash),
	})
	return err
}

func (p *Postgres) TruncateBlockHeadersAbove(ctx context.Context, chainID string, height int64) error {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	return p.queries.TruncateBlockHeadersAbove(ctx, sqlcgen.TruncateBlockHeadersAboveParams{
		ChainID: cid,
		Height:  height,
	})
}

func (p *Postgres) MarkPermanentlyExcludedFailed(ctx context.Context, chainID string, olderThanHeight int64) (int64, error) {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return 0, fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	return p.queries.MarkPermanentlyExcludedFailed(ctx, sqlcgen.MarkPermanentlyExcludedFailedParams{
		ChainID:     cid,
		BlockHeight: sql.NullInt64{Int64: olderThanHeight, Valid: true},
	})
}

func (p *Postgres) CandidatesForMerkleBatch(ctx context.Context, limit int32) ([]sqlcgen.CandidatesForMerkleBatchRow, error) {
	return p.queries.CandidatesForMerkleBatch(ctx, limit)
}

// ClosedBatches lists batches that have a root but are not anchored yet.
func (p *Postgres) ClosedBatches(ctx context.Context) ([]usecase.ClosedBatch, error) {
	rows, err := p.queries.GetClosedMerkleBatches(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]usecase.ClosedBatch, len(rows))
	for i, r := range rows {
		out[i] = usecase.ClosedBatch{ID: r.ID.String(), Root: r.MerkleRoot.String, TxCount: int(r.TxCount)}
	}
	return out, nil
}

func (p *Postgres) BeginMerkleBatchTx(ctx context.Context) (usecase.MerkleBatchTx, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &postgresMerkleBatchTx{tx: tx, q: p.queries.WithTx(tx)}, nil
}

type postgresMerkleBatchTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

func (b *postgresMerkleBatchTx) Commit() error   { return b.tx.Commit() }
func (b *postgresMerkleBatchTx) Rollback() error { return b.tx.Rollback() }

func (b *postgresMerkleBatchTx) GetOrCreateOpenBatch(ctx context.Context) (string, int, error) {
	batch, err := b.q.GetOpenMerkleBatch(ctx)
	if err == nil {
		return batch.ID.String(), int(batch.TxCount), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("get open batch: %w", err)
	}

	created, err := b.q.CreateMerkleBatch(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("create merkle batch: %w", err)
	}
	return created.ID.String(), int(created.TxCount), nil
}

func (b *postgresMerkleBatchTx) AssignCandidatesToBatch(ctx context.Context, batchID string, txIDs []string) error {
	bUUID, err := uuid.Parse(batchID)
	if err != nil {
		return fmt.Errorf("invalid batch id %q: %w", batchID, err)
	}
	uuids := make([]uuid.UUID, len(txIDs))
	for i, idStr := range txIDs {
		u, err := uuid.Parse(idStr)
		if err != nil {
			return fmt.Errorf("invalid tx id %q: %w", idStr, err)
		}
		uuids[i] = u
	}

	if err := b.q.AssignTransactionsToBatch(ctx, sqlcgen.AssignTransactionsToBatchParams{
		MerkleBatchID: uuid.NullUUID{UUID: bUUID, Valid: true},
		Column2:       uuids,
	}); err != nil {
		return fmt.Errorf("assign tx to batch: %w", err)
	}

	if _, err := b.q.IncrementBatchTxCount(ctx, sqlcgen.IncrementBatchTxCountParams{
		ID:      bUUID,
		TxCount: int32(len(txIDs)),
	}); err != nil {
		return fmt.Errorf("increment batch tx_count: %w", err)
	}

	return nil
}

func (b *postgresMerkleBatchTx) GetBatchMembers(ctx context.Context, batchID string) ([]usecase.MerkleMember, error) {
	bUUID, err := uuid.Parse(batchID)
	if err != nil {
		return nil, fmt.Errorf("invalid batch id %q: %w", batchID, err)
	}

	rows, err := b.q.GetBatchMembersForTree(ctx, uuid.NullUUID{UUID: bUUID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("get batch members: %w", err)
	}

	members := make([]usecase.MerkleMember, len(rows))
	for i, r := range rows {
		members[i] = usecase.MerkleMember{
			ID:          r.ID.String(),
			ChainID:     r.ChainID.String(),
			ChainName:   r.ChainName,
			TxHash:      r.TxHash,
			EventIndex:  int(r.EventIndex),
			FromAddress: r.FromAddress,
			ToAddress:   r.ToAddress,
			AmountRaw:   r.AmountRaw,
			AssetID:     r.AssetID.String(),
			CustomerID:  r.WalletID.String(),
		}
	}
	return members, nil
}

func (b *postgresMerkleBatchTx) CloseBatch(ctx context.Context, batchID string, root string, proofs map[string]usecase.MerkleProof) error {
	bUUID, err := uuid.Parse(batchID)
	if err != nil {
		return fmt.Errorf("invalid batch id %q: %w", batchID, err)
	}

	if _, err := b.q.CloseMerkleBatch(ctx, sqlcgen.CloseMerkleBatchParams{
		ID:         bUUID,
		MerkleRoot: sql.NullString{String: root, Valid: true},
	}); err != nil {
		return fmt.Errorf("close batch: %w", err)
	}

	for txIDStr, proof := range proofs {
		txUUID, err := uuid.Parse(txIDStr)
		if err != nil {
			return fmt.Errorf("invalid tx id %q in proofs: %w", txIDStr, err)
		}
		customer, err := uuid.Parse(proof.CustomerID)
		if err != nil {
			return fmt.Errorf("invalid customer id %q in proofs: %w", proof.CustomerID, err)
		}
		if err := b.q.InsertMerkleProof(ctx, sqlcgen.InsertMerkleProofParams{
			MerkleBatchID: bUUID,
			TransactionID: txUUID,
			ProofPath:     proof.Path,
			CustomerID:    uuid.NullUUID{UUID: customer, Valid: true},
			Salt:          sql.NullString{String: proof.Salt, Valid: true},
		}); err != nil {
			return fmt.Errorf("insert merkle proof for %s: %w", txIDStr, err)
		}
	}

	return nil
}

func (b *postgresMerkleBatchTx) AnchorBatch(ctx context.Context, batchID string, anchorChainID string, receipt usecase.AnchorReceipt) error {
	bUUID, err := uuid.Parse(batchID)
	if err != nil {
		return fmt.Errorf("invalid batch id %q: %w", batchID, err)
	}
	cUUID, err := uuid.Parse(anchorChainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", anchorChainID, err)
	}

	if _, err := b.q.AnchorMerkleBatch(ctx, sqlcgen.AnchorMerkleBatchParams{
		ID:             bUUID,
		AnchorChainID:  uuid.NullUUID{UUID: cUUID, Valid: true},
		AnchorTxHash:   sql.NullString{String: receipt.TxHash, Valid: true},
		AnchorContract: sql.NullString{String: receipt.ContractID, Valid: true},
	}); err != nil {
		return fmt.Errorf("anchor batch: %w", err)
	}
	return nil
}

type batchSettledEnvelope struct {
	EventType  string           `json:"event_type"`
	EventID    string           `json:"event_id"`
	OccurredAt string           `json:"occurred_at"`
	Data       batchSettledData `json:"data"`
}

type batchSettledData struct {
	BatchID        string  `json:"batch_id"`
	MerkleRoot     string  `json:"merkle_root"`
	TxCount        int     `json:"tx_count"`
	AnchorChain    string  `json:"anchor_chain"`
	AnchorTxHash   string  `json:"anchor_tx_hash"`
	AnchorContract string  `json:"anchor_contract"`
	AnchoredAt     *string `json:"anchored_at,omitempty"`
}

func (b *postgresMerkleBatchTx) EnqueueBatchSettledWebhooks(ctx context.Context, batchID string) error {
	bUUID, err := uuid.Parse(batchID)
	if err != nil {
		return fmt.Errorf("invalid batch id %q: %w", batchID, err)
	}

	batch, err := b.q.GetMerkleBatch(ctx, bUUID)
	if err != nil {
		return fmt.Errorf("get batch: %w", err)
	}
	if batch.Status != "anchored" {
		return fmt.Errorf("batch %s is %s, not anchored", batchID, batch.Status)
	}

	// Resolve anchor chain name
	var anchorChainName string
	if batch.AnchorChainID.Valid {
		c, err := b.q.ChainByID(ctx, batch.AnchorChainID.UUID)
		if err != nil {
			return fmt.Errorf("get anchor chain: %w", err)
		}
		anchorChainName = c.Name
	}

	var anchoredAtStr *string
	if batch.AnchoredAt.Valid {
		s := batch.AnchoredAt.Time.UTC().Format(time.RFC3339)
		anchoredAtStr = &s
	}

	data := batchSettledData{
		BatchID:        batchID,
		MerkleRoot:     batch.MerkleRoot.String,
		TxCount:        int(batch.TxCount),
		AnchorChain:    anchorChainName,
		AnchorTxHash:   batch.AnchorTxHash.String,
		AnchorContract: batch.AnchorContract.String,
		AnchoredAt:     anchoredAtStr,
	}

	env := batchSettledEnvelope{
		EventType:  "batch.settled",
		EventID:    uuid.New().String(),
		OccurredAt: time.Now().UTC().Format(time.RFC3339),
		Data:       data,
	}

	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal batch.settled payload: %w", err)
	}

	// Find distinct wallets of batch members
	wallets, err := b.q.GetWalletsForBatchMembers(ctx, uuid.NullUUID{UUID: bUUID, Valid: true})
	if err != nil {
		return fmt.Errorf("get wallets for batch: %w", err)
	}

	seenEndpoints := make(map[uuid.UUID]bool)
	for _, wID := range wallets {
		endpoints, err := b.q.ActiveEndpointsForWallet(ctx, wID)
		if err != nil {
			return fmt.Errorf("get active endpoints for wallet %s: %w", wID, err)
		}
		for _, ep := range endpoints {
			if seenEndpoints[ep] {
				continue
			}
			seenEndpoints[ep] = true

			if _, err := b.q.InsertBatchWebhookEvent(ctx, sqlcgen.InsertBatchWebhookEventParams{
				WebhookEndpointID: ep,
				MerkleBatchID:     uuid.NullUUID{UUID: bUUID, Valid: true},
				EventType:         "batch.settled",
				Payload:           payload,
			}); err != nil {
				return fmt.Errorf("insert batch webhook event for endpoint %s: %w", ep, err)
			}
		}
	}

	return nil
}

func (p *Postgres) GetTransferProof(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error) {
	tUUID, err := uuid.Parse(transferID)
	if err != nil {
		return nil, fmt.Errorf("invalid transfer_id %q: %w", transferID, err)
	}
	uUUID, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id %q: %w", userID, err)
	}

	row, err := p.queries.GetTransferProof(ctx, sqlcgen.GetTransferProofParams{
		TransferID:  tUUID,
		UserID:      uUUID,
		Environment: environment,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("db get transfer proof: %w", err)
	}

	var proofPath []entity.ProofPathEntry
	if err := json.Unmarshal(row.ProofPath, &proofPath); err != nil {
		return nil, fmt.Errorf("unmarshal proof path: %w", err)
	}

	result := &entity.TransferProof{
		TransferID: row.TransactionID.String(),
		MerkleRoot: row.MerkleRoot.String,
		ProofPath:  proofPath,
	}
	if row.CustomerID.Valid && row.Salt.Valid {
		customer := row.CustomerID.UUID.String()
		result.CustomerID, result.Salt = &customer, &row.Salt.String
	}
	if row.AnchorChain.Valid {
		result.AnchorChain = &row.AnchorChain.String
	}
	if row.AnchorTxHash.Valid {
		result.AnchorTxHash = &row.AnchorTxHash.String
	}
	if row.AnchorContract.Valid {
		result.AnchorContract = &row.AnchorContract.String
	}

	return result, nil
}

func (p *Postgres) CustomerDailyVolume(ctx context.Context, userID, environment string) ([]entity.CustomerVolume, error) {
	uUUID, err := uuid.Parse(userID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id %q: %w", userID, err)
	}

	rows, err := p.queries.CustomerDailyVolume(ctx, sqlcgen.CustomerDailyVolumeParams{
		UserID:      uUUID,
		Environment: environment,
	})
	if err != nil {
		return nil, fmt.Errorf("db customer daily volume: %w", err)
	}

	res := make([]entity.CustomerVolume, len(rows))
	for i, r := range rows {
		res[i] = entity.CustomerVolume{
			Chain:        r.Chain,
			Symbol:       r.Symbol,
			Decimals:     int(r.Decimals),
			Transfers24h: r.Transfers24h,
			VolumeRaw24h: r.VolumeRaw24h,
		}
	}
	return res, nil
}
