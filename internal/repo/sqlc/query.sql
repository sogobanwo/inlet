-- Queries mirrored from internal/repo/postgres.go, annotated for sqlc.
-- Run `sqlc generate` to produce internal/repo/sqlcgen (see sqlc.yaml).

-- name: ResolveRoute :one
SELECT id
FROM deposit_routes
WHERE monitored_account_id = $1 AND active
  AND (memo IS NULL OR (memo_type = $2 AND memo = $3))
ORDER BY (memo IS NULL)
LIMIT 1;

-- name: InsertTransfer :one
INSERT INTO transactions (
    chain_id, monitored_account_id, deposit_route_id, asset_id,
    tx_hash, event_index, outer_tx_hash, from_address, to_address,
    memo_type, memo, amount_raw, status, block_height, block_hash, confirmations)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
ON CONFLICT (chain_id, tx_hash, event_index) DO NOTHING
RETURNING id;

-- name: AdvanceCursor :execrows
UPDATE chain_sync_status
SET last_processed_height = $2,
    last_processed_block_hash = $3,
    sync_status = 'healthy',
    last_error = NULL
WHERE chain_id = $1;

-- name: DueWebhooks :many
SELECT id, webhook_endpoint_id, event_type, payload, delivery_status, retry_count
FROM webhook_events
WHERE delivery_status = 'pending'
  AND (next_retry_at IS NULL OR next_retry_at <= now())
ORDER BY created_at
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: PollConfirmations :many
-- IMPLEMENTATION.md §4.2. Idempotent under concurrent poller ticks: a row
-- already flipped by a concurrent transaction no longer matches
-- status='pending' and simply won't appear here. Every returned row WAS
-- pending before this statement ran, so status='confirmed' in the result
-- IS "just confirmed" — no separate flag needed.
UPDATE transactions t
SET confirmations = sqlc.arg(tip)::bigint - t.block_height + 1,
    status = CASE WHEN sqlc.arg(tip)::bigint - t.block_height + 1 >= sqlc.arg(confirmations_required)::int
                  THEN 'confirmed' ELSE 'pending' END
WHERE t.chain_id = sqlc.arg(chain_id) AND t.status = 'pending' AND t.block_height IS NOT NULL
RETURNING t.id, t.deposit_route_id, t.status, t.confirmations, t.block_height,
          t.tx_hash, t.event_index, t.outer_tx_hash, t.amount_raw,
          t.from_address, t.to_address, t.memo_type, t.memo, t.asset_id, t.chain_id;

-- name: ActiveEndpointsForDepositRoute :many
-- webhook_endpoints.user_id references the WALLET'S OWNING USER, not the
-- wallet directly — fan-out is per-user, matching the FK the schema
-- actually has.
SELECT we.id AS endpoint_id
FROM deposit_routes dr
JOIN wallets w ON w.id = dr.wallet_id
JOIN webhook_endpoints we ON we.user_id = w.user_id
WHERE dr.id = $1 AND we.active;

-- name: InsertWebhookEvent :one
INSERT INTO webhook_events (webhook_endpoint_id, transaction_id, event_type, payload)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: ChainTipHeight :one
-- Tip proxy for confirmation math is the INGESTER'S OWN cursor, never a
-- live RPC call — see usecase.ChainTipReader doc for why.
SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1;

-- name: TransferChainAndAsset :one
SELECT c.name AS chain_name, a.symbol AS asset_symbol, a.decimals AS asset_decimals
FROM transactions t
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE t.id = $1;

-- name: DepositRouteWalletID :one
SELECT wallet_id FROM deposit_routes WHERE id = $1;

-- name: ActiveChains :many
SELECT id, name, confirmations_required FROM chains WHERE active;

-- name: ResolveOrCreateAsset :one
-- ING-7 unknown-asset policy: atomic resolve-or-auto-provision. The no-op
-- DO UPDATE (rather than DO NOTHING) is required to get RETURNING on the
-- conflict path too — and critically, it must NOT touch decimals/active on
-- conflict, so a race between two ingesters (or a legitimate re-seed)
-- never silently downgrades an already-verified (active=true) asset back
-- toward the inserted values.
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO UPDATE
SET decimals = assets.decimals
RETURNING id, decimals, active;

-- name: ChainByName :one
SELECT id, confirmations_required FROM chains WHERE name = $1 AND active;

-- name: ActiveMonitoredAccountID :one
SELECT id FROM monitored_accounts WHERE chain_id = $1 AND address = $2 AND active;
