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
    memo_type, memo, amount_raw, status, block_height, block_hash, confirmations, muxed_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
ON CONFLICT (chain_id, tx_hash, event_index) DO UPDATE
SET status = EXCLUDED.status,
    block_height = EXCLUDED.block_height,
    block_hash = EXCLUDED.block_hash,
    confirmations = 0
WHERE transactions.status = 'orphaned'
RETURNING id;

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
-- actually has. Also matched on environment (WHK-3): a sandbox transfer
-- must never fire a production endpoint even for the same user, and
-- vice versa.
SELECT we.id AS endpoint_id
FROM deposit_routes dr
JOIN wallets w ON w.id = dr.wallet_id
JOIN webhook_endpoints we ON we.user_id = w.user_id AND we.environment = w.environment
WHERE dr.id = $1 AND we.active;

-- name: ActiveEndpointsForWallet :many
SELECT we.id AS endpoint_id
FROM wallets w
JOIN webhook_endpoints we ON we.user_id = w.user_id AND we.environment = w.environment
WHERE w.id = $1 AND we.active;

-- name: InsertWebhookEvent :one
INSERT INTO webhook_events (webhook_endpoint_id, transaction_id, event_type, payload)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: InsertBatchWebhookEvent :one
INSERT INTO webhook_events (webhook_endpoint_id, merkle_batch_id, event_type, payload)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: ChainTipHeight :one
-- Tip proxy for confirmation math is the INGESTER'S OWN cursor, never a
-- live RPC call — see usecase.ChainTipReader doc for why.
SELECT last_processed_height FROM chain_sync_status WHERE chain_id = $1;

-- name: ChainByID :one
SELECT id, name, chain_type, rpc_endpoint, confirmations_required, supports_memo, active, created_at, block_time_seconds
FROM chains
WHERE id = $1;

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
-- toward the inserted values. (xmax = 0) is Postgres's standard signal for
-- "this row was actually INSERTed by this statement," not updated via the
-- ON CONFLICT branch — needed by ADM-1's audit wiring to fire only on a
-- genuine first-sight auto-provision, not every resolve of an existing row.
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO UPDATE
SET decimals = assets.decimals
RETURNING id, decimals, active, (xmax = 0) AS was_inserted;

-- name: ChainByName :one
SELECT id, confirmations_required FROM chains WHERE name = $1 AND active;

-- name: ActiveMonitoredAccountID :one
SELECT id FROM monitored_accounts WHERE chain_id = $1 AND address = $2 AND active;

-- name: AdminByEmail :one
SELECT id, password_hash, active, role FROM admin_users WHERE email = $1;

-- name: CreateAdminSession :one
INSERT INTO admin_sessions (admin_user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING id;

-- name: TouchAdminLastLogin :exec
UPDATE admin_users SET last_login_at = now() WHERE id = $1;

-- name: AdminSessionLookup :one
-- Session auth: token hash -> active, non-expired admin identity in one
-- query. Mirrors APIKeyAuth's KeyLookup shape (hash -> validity), extended
-- to also return the admin's id/role since audit rows need admin_user_id.
SELECT au.id AS admin_user_id, au.role
FROM admin_sessions s
JOIN admin_users au ON au.id = s.admin_user_id
WHERE s.token_hash = $1 AND s.expires_at > now() AND au.active;

-- name: CreateMonitoredAccount :one
INSERT INTO monitored_accounts (chain_id, address)
VALUES ($1, $2)
RETURNING id;

-- name: DeactivateMonitoredAccount :execrows
UPDATE monitored_accounts SET active = false WHERE id = $1;

-- name: InsertAdminAuditLog :exec
-- Written inside the SAME transaction as the mutation it records
-- (AdminMutationTx), satisfying FR-AUD-2's atomicity requirement — the
-- prior AdminAudit HTTP-middleware design couldn't deliver this, since it
-- wrapped a handler whose own transaction had already committed by the
-- time the middleware ran.
INSERT INTO admin_audit_log (admin_user_id, action, entity_type, entity_id, detail, ip_address)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: APIKeyLookup :one
-- Customer auth: key hash -> owning user + environment in one query,
-- mirroring AdminSessionLookup's shape (hash -> identity, not just bool).
SELECT u.id AS user_id, ak.environment
FROM api_keys ak
JOIN users u ON u.id = ak.user_id
WHERE ak.key_hash = $1 AND ak.active;

-- name: CreateWallet :one
INSERT INTO wallets (user_id, environment, label)
VALUES ($1, $2, $3)
RETURNING id, user_id, environment, label, created_at;

-- name: GetWalletForUser :one
-- Environment scoping happens HERE, same principle as the existing
-- user_id scoping: a sandbox key querying a production wallet must be
-- indistinguishable from that wallet not existing (FR-TEN-2 / API-4).
SELECT id, user_id, environment, label, created_at
FROM wallets WHERE id = $1 AND user_id = $2 AND environment = $3;

-- name: ActiveMonitoredAccountForChain :one
-- v1 simplification: one shared custodial account per chain hands out new
-- deposit routes. The newest wins, so adding an address moves new customers to
-- it while the older ones stay watched for the routes they already have.
SELECT id, address FROM monitored_accounts WHERE chain_id = $1 AND active ORDER BY created_at DESC, id LIMIT 1;

-- name: HasWholeAccountRoute :one
-- The unique index is NULLS NOT DISTINCT regardless of `active` — a
-- deactivated whole-account route (T15b: deactivate, never delete) still
-- occupies its slot, so this check must not filter on active either.
SELECT EXISTS(SELECT 1 FROM deposit_routes WHERE monitored_account_id = $1 AND memo IS NULL) AS taken;

-- name: InsertWholeAccountRoute :one
INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id)
VALUES ($1, $2, $3)
RETURNING id, memo_type, memo;

-- name: NextIDMemo :one
-- IMPLEMENTATION.md §6: monotonically increasing uint64 starting above
-- 1000. This picks a good candidate; the unique index (T12b) is the actual
-- collision defense — the caller retries on violation, recomputing this.
SELECT COALESCE(MAX(memo::numeric), 1000)::bigint AS next_memo
FROM deposit_routes
WHERE monitored_account_id = $1 AND memo_type = 'id';

-- name: InsertMemoRoute :one
INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
VALUES ($1, $2, $3, 'id', $4)
RETURNING id, memo_type, memo;

-- name: DepositRouteForUser :one
SELECT dr.id, dr.monitored_account_id, ma.chain_id, dr.wallet_id, ma.address,
       dr.memo_type, dr.memo, dr.active
FROM deposit_routes dr
JOIN wallets w ON w.id = dr.wallet_id
JOIN monitored_accounts ma ON ma.id = dr.monitored_account_id
WHERE dr.id = $1 AND w.user_id = $2 AND w.environment = $3;

-- name: DeactivateDepositRouteForUser :execrows
-- Scoped update, not a separate ownership check + update — a route
-- belonging to a different customer's wallet matches zero rows, same
-- no-existence-leak pattern as GetWalletForUser.
UPDATE deposit_routes dr
SET active = false
FROM wallets w
WHERE dr.id = $1 AND dr.wallet_id = w.id AND w.user_id = $2;

-- name: LockAccountForRouteCreation :exec
-- Serializes deposit-route creation per account, inside the SAME
-- transaction as the check+insert (pg_advisory_xact_lock auto-releases at
-- COMMIT/ROLLBACK, never needs manual unlock). The hammer test (API-2)
-- proved optimistic retry-on-unique-violation alone isn't sufficient under
-- real concurrency: a losing worker can repeatedly read a stale MAX(memo)
-- before any winner commits. This closes that race entirely for one
-- account's allocation queue, while leaving unrelated accounts fully
-- unserialized (hashtext keys the lock to the account id).
SELECT pg_advisory_xact_lock(hashtext($1::text)::bigint);

-- name: ListTransfersForCustomer :many
SELECT t.id, c.name AS chain, t.monitored_account_id, t.deposit_route_id,
       t.asset_id, a.symbol AS asset_symbol, a.decimals AS asset_decimals,
       a.contract_or_issuer AS asset_issuer, a.active AS asset_verified,
       t.tx_hash, t.event_index, t.outer_tx_hash, t.from_address, t.to_address,
       t.memo_type, t.memo, t.amount_raw, t.status, t.block_height, t.block_hash,
       t.confirmations, t.created_at
FROM transactions t
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
JOIN wallets w ON w.id = dr.wallet_id
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE w.user_id = sqlc.arg(user_id)
  AND w.environment = sqlc.arg(environment)
  AND (sqlc.narg(wallet_id)::uuid IS NULL OR dr.wallet_id = sqlc.narg(wallet_id))
  AND (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status))
  AND (sqlc.narg(memo)::text IS NULL OR t.memo = sqlc.narg(memo))
ORDER BY t.created_at DESC
LIMIT sqlc.arg(limit_count) OFFSET sqlc.arg(offset_count);

-- name: GetTransferForCustomer :one
SELECT t.id, c.name AS chain, t.monitored_account_id, t.deposit_route_id,
       t.asset_id, a.symbol AS asset_symbol, a.decimals AS asset_decimals,
       a.contract_or_issuer AS asset_issuer, a.active AS asset_verified,
       t.tx_hash, t.event_index, t.outer_tx_hash, t.from_address, t.to_address,
       t.memo_type, t.memo, t.amount_raw, t.status, t.block_height, t.block_hash,
       t.confirmations, t.created_at
FROM transactions t
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
JOIN wallets w ON w.id = dr.wallet_id
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE t.id = sqlc.arg(transfer_id) AND w.user_id = sqlc.arg(user_id) AND w.environment = sqlc.arg(environment);

-- name: InsertAPIKey :one
INSERT INTO api_keys (user_id, key_hash, environment, active)
VALUES ($1, $2, $3, true)
RETURNING id;

-- name: DeactivateAPIKey :execrows
UPDATE api_keys SET active = false WHERE id = $1;

-- name: TransferByID :one
-- Internal/admin-context fetch (no customer scoping) — used by the
-- webhook-enqueue primitive to build a payload from the transfer's
-- CURRENT state, re-read fresh inside the same transaction as whatever
-- state change (confirmation, future failure) triggered the enqueue.
SELECT t.id, c.name AS chain, t.monitored_account_id, t.deposit_route_id,
       t.asset_id, a.symbol AS asset_symbol, a.decimals AS asset_decimals,
       a.contract_or_issuer AS asset_issuer, a.active AS asset_verified,
       t.tx_hash, t.event_index, t.outer_tx_hash, t.from_address, t.to_address,
       t.memo_type, t.memo, t.amount_raw, t.status, t.block_height, t.block_hash,
       t.confirmations, t.created_at
FROM transactions t
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE t.id = $1;

-- name: ClaimDueWebhook :one
-- Claims exactly one due webhook event, joined with its endpoint's URL and
-- signing secret. FOR UPDATE OF e SKIP LOCKED lets concurrent dispatcher
-- replicas each grab a different row without blocking each other (WHK-2's
-- no-double-delivery guarantee) — must run inside the SAME transaction
-- that eventually marks the row delivered/retried/failed, since the lock
-- releases at COMMIT, not at SELECT. Only active endpoints are eligible —
-- a customer-deactivated endpoint's events stay pending rather than being
-- attempted, distinct from a "dead" endpoint (still active, but failing).
SELECT e.id, e.webhook_endpoint_id, e.event_type, e.payload, e.retry_count,
       ep.url, ep.signing_secret
FROM webhook_events e
JOIN webhook_endpoints ep ON ep.id = e.webhook_endpoint_id
WHERE e.delivery_status = 'pending'
  AND (e.next_retry_at IS NULL OR e.next_retry_at <= now())
  AND ep.active
ORDER BY e.created_at
LIMIT 1
FOR UPDATE OF e SKIP LOCKED;

-- name: MarkWebhookDelivered :exec
UPDATE webhook_events
SET delivery_status = 'delivered', delivered_at = now(), last_attempted_at = now()
WHERE id = $1;

-- name: MarkWebhookRetry :exec
UPDATE webhook_events
SET retry_count = retry_count + 1, next_retry_at = $2, last_attempted_at = now()
WHERE id = $1;

-- name: MarkWebhookFailed :exec
UPDATE webhook_events
SET delivery_status = 'failed', retry_count = retry_count + 1, last_attempted_at = now(), failure_reason = $2
WHERE id = $1;

-- name: InsertWebhookEndpoint :one
INSERT INTO webhook_endpoints (user_id, url, signing_secret, environment)
VALUES ($1, $2, $3, $4)
RETURNING id, url, environment, active;

-- name: DeactivateWebhookEndpointForUser :execrows
UPDATE webhook_endpoints SET active = false WHERE id = $1 AND user_id = $2;

-- name: InsertAdminUser :one
INSERT INTO admin_users (email, display_name, role, password_hash)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: DeactivateAdminUser :execrows
UPDATE admin_users SET active = false WHERE id = $1;

-- name: GetMonitoredAccountForAudit :one
SELECT chain_id, address, active FROM monitored_accounts WHERE id = $1 FOR UPDATE;

-- name: GetAPIKeyForAudit :one
SELECT user_id, environment, active FROM api_keys WHERE id = $1 FOR UPDATE;

-- name: GetAdminUserForAudit :one
SELECT email, role, active FROM admin_users WHERE id = $1 FOR UPDATE;

-- name: OpenReconciliationCase :one
INSERT INTO reconciliation_cases (transaction_id)
VALUES ($1)
RETURNING id, status, opened_at;

-- name: GetReconciliationCaseForUpdate :one
-- FOR UPDATE OF rc: prevents two admins racing to resolve/write-off the
-- SAME case simultaneously — the lock holds for the whole action's
-- transaction, released only at commit/rollback.
SELECT rc.id, rc.status, rc.transaction_id, t.monitored_account_id, t.deposit_route_id
FROM reconciliation_cases rc
JOIN transactions t ON t.id = rc.transaction_id
WHERE rc.id = $1
FOR UPDATE OF rc;

-- name: AssignReconciliationCase :exec
UPDATE reconciliation_cases
SET assigned_admin_id = $2,
    status = CASE WHEN status = 'open' THEN 'investigating' ELSE status END
WHERE id = $1;

-- name: DepositRouteBelongsToAccount :one
-- Guards against misrouting: the route ops picks must belong to the SAME
-- monitored account the funds actually landed in.
SELECT EXISTS(SELECT 1 FROM deposit_routes WHERE id = $1 AND monitored_account_id = $2) AS matches;

-- name: RouteTransactionForReconciliation :execrows
-- The IS NULL guard is defense in depth: reconciliation_cases.transaction_id
-- is UNIQUE, so this should never race against another route attempt in
-- practice, but the guard costs nothing and turns a would-be silent
-- overwrite into a clean zero-rows-affected signal instead.
UPDATE transactions SET deposit_route_id = $2 WHERE id = $1 AND deposit_route_id IS NULL;

-- name: ResolveReconciliationCase :exec
UPDATE reconciliation_cases
SET status = 'resolved', resolved_by_admin_id = $2, resolved_at = now()
WHERE id = $1;

-- name: WriteOffReconciliationCase :exec
UPDATE reconciliation_cases
SET status = 'written_off', resolution_note = $2, resolved_by_admin_id = $3, resolved_at = now()
WHERE id = $1;

-- name: ListReconciliationQueue :many
SELECT v.transaction_id, v.chain, v.address, v.tx_hash, v.event_index, v.memo_type, v.memo, v.symbol,
       v.amount_raw, v.created_at,
       v.age::bigint AS age_seconds,
       v.case_id, v.case_status, v.assigned_admin_id, v.muxed_id,
       t.from_address, a.decimals AS asset_decimals, a.contract_or_issuer AS asset_issuer,
       a.active AS asset_verified
FROM admin_v_reconciliation_queue v
JOIN transactions t ON t.id = v.transaction_id
JOIN assets a ON a.id = t.asset_id
ORDER BY v.created_at;

-- name: GetChainSyncForUpdate :one
SELECT sync_status, last_error, last_processed_height
FROM chain_sync_status WHERE chain_id = $1 FOR UPDATE;

-- name: SetChainSyncStatus :exec
UPDATE chain_sync_status SET sync_status = $2, last_error = $3 WHERE chain_id = $1;

-- name: ChainSyncState :one
SELECT sync_status, last_processed_height FROM chain_sync_status WHERE chain_id = $1;

-- name: ChainSyncCursor :one
SELECT sync_status, last_processed_height, COALESCE(last_processed_block_hash, '')::text AS last_processed_block_hash
FROM chain_sync_status WHERE chain_id = $1;

-- name: AdvanceCursor :execrows
UPDATE chain_sync_status
SET last_processed_height = $2,
    last_processed_block_hash = $3,
    cursor_advanced_at = now(),
    sync_status = CASE WHEN sync_status = 'halted' THEN 'halted' ELSE 'healthy' END,
    last_error  = CASE WHEN sync_status = 'halted' THEN last_error ELSE NULL END
WHERE chain_id = $1;

-- name: InitCursor :execrows
-- Only a chain that has never processed a block can be moved, so a restart
-- can never skip ledgers.
UPDATE chain_sync_status
SET last_processed_height = $2, cursor_advanced_at = now()
WHERE chain_id = $1 AND last_processed_height = 0;

-- name: RecordChainSyncError :exec
UPDATE chain_sync_status
SET last_error  = CASE WHEN sync_status = 'halted' THEN last_error ELSE sqlc.arg(last_error)::text END,
    sync_status = CASE WHEN sync_status = 'halted' THEN 'halted' ELSE 'lagging' END
WHERE chain_id = sqlc.arg(chain_id);

-- name: ListChainHealth :many
-- COALESCE: every chain has a cursor row since the 000004 trigger+backfill,
-- so these only pin non-null Go types.
SELECT chain_id, name, active,
       COALESCE(last_processed_height, 0)::bigint AS last_processed_height,
       last_processed_block_hash,
       COALESCE(sync_status, 'unknown')::text AS sync_status,
       last_error,
       COALESCE(EXTRACT(EPOCH FROM cursor_age), 0)::bigint AS cursor_age_seconds,
       COALESCE(pending_transfers, 0)::bigint AS pending_transfers,
       COALESCE(unrouted_transfers, 0)::bigint AS unrouted_transfers
FROM admin_v_chain_health
ORDER BY name;

-- name: ListWebhookHealth :many
SELECT endpoint_id, owner_email, url, active,
       COALESCE(pending, 0)::bigint   AS pending,
       COALESCE(failed, 0)::bigint    AS failed,
       COALESCE(delivered, 0)::bigint AS delivered,
       (oldest_pending_at IS NOT NULL)::bool AS has_oldest_pending,
       COALESCE(oldest_pending_at, 'epoch'::timestamptz)::timestamptz AS oldest_pending_at,
       COALESCE(EXTRACT(EPOCH FROM (now() - oldest_pending_at)), 0)::bigint AS oldest_pending_age_seconds
FROM admin_v_webhook_health
ORDER BY failed DESC, pending DESC;

-- name: ListCustomers :many
SELECT id, email, org_name, kyc_status, created_at, updated_at
FROM users
WHERE (sqlc.narg(kyc_status)::text IS NULL OR kyc_status = sqlc.narg(kyc_status))
ORDER BY created_at DESC, id
LIMIT sqlc.arg(limit_count) OFFSET sqlc.arg(offset_count);

-- name: GetCustomer :one
SELECT u.id, u.email, u.org_name, u.kyc_status, u.created_at, u.updated_at,
       (SELECT count(*) FROM wallets w WHERE w.user_id = u.id) AS wallet_count
FROM users u
WHERE u.id = $1;

-- name: GetCustomerKYCForUpdate :one
SELECT kyc_status FROM users WHERE id = $1 FOR UPDATE;

-- name: SetCustomerKYCStatus :exec
UPDATE users SET kyc_status = $2 WHERE id = $1;

-- =====================================================================
-- ============================ EVM & REORG RECONCILER (§4.1) ===========
-- =====================================================================

-- name: RecordBlockHeader :exec
INSERT INTO chain_block_headers (chain_id, height, block_hash, parent_hash)
VALUES ($1, $2, $3, $4)
ON CONFLICT (chain_id, height) DO UPDATE
SET block_hash = EXCLUDED.block_hash, parent_hash = EXCLUDED.parent_hash;

-- name: BlockHeaderAtHeight :one
SELECT block_hash, parent_hash FROM chain_block_headers
WHERE chain_id = $1 AND height = $2;

-- name: TruncateBlockHeadersAbove :exec
DELETE FROM chain_block_headers
WHERE chain_id = $1 AND height > $2;

-- name: OrphanTransfersByBlockHash :execrows
UPDATE transactions
SET status = 'orphaned'
WHERE chain_id = $1 AND block_hash = $2 AND status != 'orphaned';

-- name: RewindCursor :execrows
UPDATE chain_sync_status
SET last_processed_height = $2,
    last_processed_block_hash = $3,
    sync_status = 'healthy',
    last_error = NULL
WHERE chain_id = $1;

-- name: MarkPermanentlyExcludedFailed :execrows
UPDATE transactions
SET status = 'failed'
WHERE chain_id = $1
  AND status = 'orphaned'
  AND block_height <= $2;

-- name: CandidatesForMerkleBatch :many
-- Only credited deposits: a proof names the customer, so a deposit held for
-- review waits until staff credit it.
SELECT t.id, t.chain_id, c.name AS chain_name, t.tx_hash, t.event_index, t.from_address, t.to_address,
       t.amount_raw, t.asset_id, t.status, t.confirmations
FROM transactions t
JOIN chains c ON c.id = t.chain_id
WHERE t.merkle_batch_id IS NULL
  AND t.deposit_route_id IS NOT NULL
  AND t.status = 'confirmed'
  AND t.confirmations >= c.confirmations_required
ORDER BY t.created_at ASC
LIMIT $1;

-- name: GetOpenMerkleBatch :one
SELECT id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract
FROM merkle_batches
WHERE status = 'open'
ORDER BY opened_at ASC
LIMIT 1;

-- name: CreateMerkleBatch :one
INSERT INTO merkle_batches (status, tx_count, opened_at)
VALUES ('open', 0, now())
RETURNING id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract;

-- name: AssignTransactionsToBatch :exec
UPDATE transactions
SET merkle_batch_id = $1
WHERE id = ANY($2::uuid[]);

-- name: IncrementBatchTxCount :one
UPDATE merkle_batches
SET tx_count = tx_count + $2
WHERE id = $1
RETURNING id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract;

-- name: GetBatchMembersForTree :many
SELECT t.id, t.chain_id, c.name AS chain_name, t.tx_hash, t.event_index, t.from_address, t.to_address,
       t.amount_raw, t.asset_id, dr.wallet_id
FROM transactions t
JOIN chains c ON c.id = t.chain_id
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
WHERE t.merkle_batch_id = $1
ORDER BY t.created_at ASC, t.id ASC;

-- name: CloseMerkleBatch :one
UPDATE merkle_batches
SET status = 'closed',
    merkle_root = $2,
    closed_at = now()
WHERE id = $1 AND status = 'open'
RETURNING id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract;

-- name: InsertMerkleProof :exec
INSERT INTO merkle_proofs (merkle_batch_id, transaction_id, proof_path, customer_id, salt)
VALUES ($1, $2, $3, $4, $5);

-- name: GetTransferProof :one
SELECT p.id, p.merkle_batch_id, p.transaction_id, p.proof_path, p.customer_id, p.salt,
       b.merkle_root, b.status AS batch_status,
       c.name AS anchor_chain, b.anchor_tx_hash, b.anchor_contract
FROM merkle_proofs p
JOIN merkle_batches b ON b.id = p.merkle_batch_id
JOIN transactions t ON t.id = p.transaction_id
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
JOIN wallets w ON w.id = dr.wallet_id
LEFT JOIN chains c ON c.id = b.anchor_chain_id
WHERE p.transaction_id = sqlc.arg(transfer_id)
  AND w.user_id = sqlc.arg(user_id)
  AND w.environment = sqlc.arg(environment);

-- name: GetMerkleBatch :one
SELECT id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract
FROM merkle_batches
WHERE id = $1;

-- name: GetClosedMerkleBatches :many
SELECT id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract
FROM merkle_batches
WHERE status = 'closed'
ORDER BY closed_at ASC;

-- name: AnchorMerkleBatch :one
UPDATE merkle_batches
SET status = 'anchored',
    anchor_chain_id = $2,
    anchor_tx_hash = $3,
    anchor_contract = $4,
    anchored_at = now()
WHERE id = $1 AND status = 'closed'
RETURNING id, merkle_root, tx_count, status, anchor_chain_id, anchor_tx_hash, opened_at, closed_at, anchored_at, anchor_contract;

-- name: GetWalletsForBatchMembers :many
SELECT DISTINCT d.wallet_id
FROM transactions t
JOIN deposit_routes d ON d.id = t.deposit_route_id
WHERE t.merkle_batch_id = $1 AND t.deposit_route_id IS NOT NULL;

-- name: CustomerDailyVolume :many
-- VOL-1 (PRD P1-3): Confirmed trailing-24h volume by chain/asset for customer.
-- Airtight tenant scoping: joined through deposit_routes -> wallets (w.user_id, w.environment).
-- amount_raw is NUMERIC(78,0) -> sum(t.amount_raw) is NUMERIC -> text cast keeps base-unit string without float loss.
SELECT c.name AS chain,
       a.symbol,
       a.decimals,
       count(*)::bigint AS transfers_24h,
       COALESCE(sum(t.amount_raw), 0)::text AS volume_raw_24h
FROM transactions t
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
JOIN wallets w ON w.id = dr.wallet_id
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE w.user_id = sqlc.arg(user_id)
  AND w.environment = sqlc.arg(environment)
  AND t.status = 'confirmed'
  AND a.active -- a worthless look-alike token must not count as volume
  AND t.created_at > now() - interval '24 hours'
GROUP BY c.name, a.symbol, a.decimals
ORDER BY c.name ASC, a.symbol ASC;


-- name: ListWalletsForCustomer :many
SELECT id, label, created_at FROM wallets
WHERE user_id = $1 AND environment = $2
ORDER BY created_at;

-- name: ListDepositRoutesForCustomer :many
SELECT dr.id, dr.wallet_id, c.name AS chain, ma.address, dr.memo_type, dr.memo, dr.active, dr.created_at
FROM deposit_routes dr
JOIN wallets w ON w.id = dr.wallet_id
JOIN monitored_accounts ma ON ma.id = dr.monitored_account_id
JOIN chains c ON c.id = dr.chain_id
WHERE w.user_id = $1 AND w.environment = $2
ORDER BY dr.created_at DESC;

-- name: ListWebhookEndpointsForCustomer :many
SELECT id, url, active, created_at FROM webhook_endpoints
WHERE user_id = $1 AND environment = $2
ORDER BY created_at DESC;

-- name: ListWebhookEventsForCustomer :many
SELECT e.id, e.event_type, ep.url, e.transaction_id, e.merkle_batch_id, e.delivery_status,
       e.retry_count, e.next_retry_at, e.failure_reason, e.created_at
FROM webhook_events e
JOIN webhook_endpoints ep ON ep.id = e.webhook_endpoint_id
WHERE ep.user_id = $1 AND ep.environment = $2
ORDER BY e.created_at DESC
LIMIT 50;

-- name: ListProofBatchesForCustomer :many
-- Only batches holding at least one of the caller's transfers. tx_count covers
-- every customer in the batch, exactly as published on-chain.
SELECT b.id, b.merkle_root, b.status, b.tx_count, b.anchor_tx_hash, b.anchor_contract,
       b.closed_at, b.anchored_at, array_agg(t.id)::uuid[] AS transfer_ids
FROM merkle_batches b
JOIN transactions t ON t.merkle_batch_id = b.id
JOIN deposit_routes dr ON dr.id = t.deposit_route_id
JOIN wallets w ON w.id = dr.wallet_id
WHERE w.user_id = $1 AND w.environment = $2 AND b.status <> 'open'
GROUP BY b.id
ORDER BY b.closed_at DESC
LIMIT 50;

-- ===================================================== staff console

-- name: EnsureVerifiedAsset :exec
-- Trusts a well-known asset the first time it is seen. DO NOTHING keeps any
-- later staff decision about it.
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
VALUES ($1, $2, $3, $4, true)
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

-- name: StaffListAssets :many
SELECT a.id, c.name AS chain, a.symbol, a.contract_or_issuer, a.decimals, a.active, a.created_at,
       (SELECT count(*) FROM transactions t WHERE t.asset_id = a.id)::bigint AS transfer_count
FROM assets a
JOIN chains c ON c.id = a.chain_id
WHERE c.active
ORDER BY a.active, a.created_at DESC;

-- name: AssetForUpdate :one
-- Conflicts with the key-share lock an inserted transfer holds on its asset, so
-- approval waits for blocks being written and then sees their transfers.
SELECT symbol, contract_or_issuer, active FROM assets WHERE id = $1 FOR UPDATE;

-- name: SetAssetActive :exec
UPDATE assets SET active = $2 WHERE id = $1;

-- name: UnannouncedTransfersForAsset :many
SELECT t.id, t.deposit_route_id FROM transactions t
WHERE t.asset_id = $1 AND t.status = 'confirmed' AND t.deposit_route_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM webhook_events e WHERE e.transaction_id = t.id AND e.event_type = 'tx.confirmed')
ORDER BY t.created_at;

-- name: StaffListTransfers :many
SELECT t.id, c.name AS chain, a.symbol AS asset_symbol, a.decimals AS asset_decimals,
       a.contract_or_issuer AS asset_issuer, a.active AS asset_verified,
       t.tx_hash, t.from_address, t.to_address, t.memo_type, t.memo, t.amount_raw, t.status,
       t.block_height, t.created_at, t.deposit_route_id,
       u.id AS customer_id, u.email AS customer_email, w.label AS wallet_label
FROM transactions t
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
LEFT JOIN deposit_routes dr ON dr.id = t.deposit_route_id
LEFT JOIN wallets w ON w.id = dr.wallet_id
LEFT JOIN users u ON u.id = w.user_id
WHERE (sqlc.narg(status)::text IS NULL OR t.status = sqlc.narg(status))
  AND (sqlc.narg(search)::text IS NULL
       OR sqlc.narg(search) IN (t.tx_hash, t.memo, t.from_address, t.to_address, u.email, t.id::text))
ORDER BY t.created_at DESC
LIMIT sqlc.arg(limit_count) OFFSET sqlc.arg(offset_count);

-- name: StaffRoutesForTransfer :many
-- Routes an unmatched transfer could go to: those on the address it was sent to.
SELECT dr.id, dr.memo, dr.active, w.id AS wallet_id, w.label AS wallet_label, u.email AS customer_email
FROM transactions t
JOIN deposit_routes dr ON dr.monitored_account_id = t.monitored_account_id
JOIN wallets w ON w.id = dr.wallet_id
JOIN users u ON u.id = w.user_id
WHERE t.id = sqlc.arg(transfer_id)
  AND (sqlc.arg(search)::text = '' OR dr.memo = sqlc.arg(search) OR w.id::text = sqlc.arg(search)
       OR strpos(lower(COALESCE(w.label, '')), lower(sqlc.arg(search))) > 0
       OR strpos(lower(u.email), lower(sqlc.arg(search))) > 0)
ORDER BY dr.active DESC, dr.created_at DESC
LIMIT 20;

-- name: StaffListAudit :many
SELECT l.id, l.action, l.entity_type, l.entity_id, l.detail, l.created_at, au.email AS admin_email
FROM admin_audit_log l
JOIN admin_users au ON au.id = l.admin_user_id
ORDER BY l.created_at DESC, l.id
LIMIT $1 OFFSET $2;

-- name: StaffListMembers :many
SELECT id, email, display_name, role, active, last_login_at, created_at
FROM admin_users
WHERE email <> $1
ORDER BY active DESC, created_at;

-- name: StaffMember :one
SELECT id, email, display_name, role FROM admin_users WHERE id = $1;

-- name: StaffListAddresses :many
SELECT ma.id, c.id AS chain_id, c.name AS chain, ma.address, ma.active, ma.created_at,
       (SELECT count(*) FROM deposit_routes dr WHERE dr.monitored_account_id = ma.id AND dr.active)::bigint AS route_count
FROM monitored_accounts ma
JOIN chains c ON c.id = ma.chain_id
ORDER BY ma.active DESC, ma.created_at;

-- name: DeleteAdminSession :exec
DELETE FROM admin_sessions WHERE token_hash = $1;

-- name: CreateCustomer :one
INSERT INTO users (email, org_name) VALUES ($1, $2) RETURNING id;

-- name: StaffListAPIKeys :many
SELECT id, environment, active, created_at FROM api_keys WHERE user_id = $1 ORDER BY active DESC, created_at DESC;

-- name: InsertBusinessMember :one
INSERT INTO business_members (user_id, email, display_name, password_hash, role)
VALUES ($1, $2, $3, $4, $5) RETURNING id;

-- name: BusinessMemberByEmail :one
SELECT m.id, m.user_id, m.display_name, m.role, m.password_hash, COALESCE(u.org_name, u.email)::text AS business_name
FROM business_members m JOIN users u ON u.id = m.user_id WHERE m.email = $1;

-- name: BusinessMemberByID :one
SELECT id, user_id, email, display_name, role, password_hash FROM business_members WHERE id = $1;

-- name: SetBusinessPassword :exec
UPDATE business_members SET password_hash = $2 WHERE id = $1;

-- name: SetBusinessRole :one
UPDATE business_members SET role = $3 WHERE id = $1 AND user_id = $2 RETURNING display_name;

-- name: DeleteBusinessMember :one
-- Signs them out too: their sessions go with the row.
DELETE FROM business_members WHERE id = $1 AND user_id = $2 RETURNING email, display_name;

-- name: TouchBusinessLogin :exec
UPDATE business_members SET last_login_at = now() WHERE id = $1;

-- name: InsertBusinessSession :exec
INSERT INTO business_sessions (token_hash, member_id, expires_at) VALUES ($1, $2, $3);

-- name: BusinessSessionLookup :one
SELECT m.id, m.user_id, m.email, m.display_name, m.role, COALESCE(u.org_name, u.email)::text AS business_name
FROM business_sessions s
JOIN business_members m ON m.id = s.member_id
JOIN users u ON u.id = m.user_id
WHERE s.token_hash = $1 AND s.expires_at > now();

-- name: DeleteBusinessSession :exec
DELETE FROM business_sessions WHERE token_hash = $1;

-- name: DeleteExpiredBusinessSessions :exec
DELETE FROM business_sessions WHERE expires_at <= now();

-- name: DeleteBusinessMemberSessions :exec
-- keep is the token hash to leave signed in, or empty for none.
DELETE FROM business_sessions WHERE member_id = $1 AND token_hash <> sqlc.arg(keep)::text;

-- name: LockBusiness :one
-- Serializes changes to one business's team and keys.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: ListBusinessMembers :many
SELECT id, email, display_name, role, last_login_at, created_at
FROM business_members WHERE user_id = $1 ORDER BY created_at, id;

-- name: ListBusinessInvites :many
-- Not new-password links, which are invites to people already in the team.
SELECT i.id, i.email, i.role, i.expires_at FROM business_invites i
WHERE i.user_id = $1 AND i.expires_at > now()
  AND NOT EXISTS (SELECT 1 FROM business_members m WHERE m.email = i.email)
ORDER BY i.created_at DESC;

-- name: CountBusinessTeam :one
SELECT ((SELECT count(*) FROM business_members m WHERE m.user_id = $1)
      + (SELECT count(*) FROM business_invites i WHERE i.user_id = $1 AND i.expires_at > now()))::bigint AS total;

-- name: UpsertBusinessInvite :exec
INSERT INTO business_invites (user_id, email, role, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, email) DO UPDATE
SET role = EXCLUDED.role, token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at, created_at = now();

-- name: BusinessInviteByToken :one
SELECT i.email, i.role, COALESCE(u.org_name, u.email)::text AS business_name,
       EXISTS (SELECT 1 FROM business_members m WHERE m.user_id = i.user_id AND m.email = i.email) AS is_member
FROM business_invites i JOIN users u ON u.id = i.user_id
WHERE i.token_hash = $1 AND i.expires_at > now();

-- name: TakeBusinessInvite :one
DELETE FROM business_invites WHERE token_hash = $1 AND expires_at > now()
RETURNING user_id, email, role;

-- name: DeleteBusinessInvite :one
DELETE FROM business_invites WHERE id = $1 AND user_id = $2 RETURNING email;

-- name: DeleteBusinessInviteFor :exec
DELETE FROM business_invites WHERE user_id = $1 AND email = $2;

-- name: ListBusinessAPIKeys :many
SELECT k.id, k.name, k.hint, k.environment, k.active, k.created_at, m.display_name AS created_by
FROM api_keys k LEFT JOIN business_members m ON m.id = k.created_by
WHERE k.user_id = $1 ORDER BY k.active DESC, k.created_at DESC LIMIT 200;

-- name: CountActiveAPIKeys :one
SELECT count(*) FROM api_keys WHERE user_id = $1 AND active;

-- name: InsertBusinessAPIKey :one
INSERT INTO api_keys (user_id, key_hash, environment, name, hint, created_by)
VALUES ($1, $2, 'sandbox', $3, $4, $5) RETURNING id;

-- name: RevokeBusinessAPIKey :one
UPDATE api_keys SET active = false WHERE id = $1 AND user_id = $2 AND active
RETURNING COALESCE(name, 'a key made by Inlet')::text AS name;

-- name: ServiceStatus :one
-- For the public status check, so it says what works and nothing else.
SELECT
    EXISTS (SELECT 1 FROM chain_sync_status s JOIN chains c ON c.id = s.chain_id
            WHERE c.name = 'stellar' AND s.sync_status <> 'halted'
              AND s.cursor_advanced_at > now() - interval '5 minutes')::bool AS deposits,
    COALESCE(NOT EXISTS (SELECT 1 FROM merkle_batches
                WHERE status = 'closed' AND closed_at < now() - interval '1 hour'), false)::bool AS proofs,
    COALESCE(NOT EXISTS (SELECT 1 FROM email_outbox
                WHERE (status = 'pending' AND attempts > 0 AND expires_at < created_at + interval '2 days'
                       AND created_at < now() - interval '5 minutes')
                   OR (status = 'failed' AND created_at > now() - interval '30 minutes'
                       AND last_error LIKE 'expired%')), false)::bool AS emails;

-- name: AllOwnerEmails :many
SELECT email FROM business_members WHERE role = 'owner' ORDER BY email;
