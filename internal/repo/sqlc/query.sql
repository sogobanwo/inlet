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
    memo_type, memo, amount_raw, status, block_height, block_hash)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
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
