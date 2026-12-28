# Implementation Guide — Chain-Agnostic Deposit Monitoring Platform

|                          |                                                             |
| ------------------------ | ----------------------------------------------------------- |
| **Date**                 | July 14, 2026                                               |
| **Stack**                | Go services · PostgreSQL 15+ (developed/tested on 16)       |
| **Authoritative schema** | `schema_v3.sql` (v3.1) — migrations baseline                |
| **Companion docs**       | `PRD.md` · `FRD.md` (requirement IDs referenced throughout) |

---

## 1. Architecture Overview

```
                          ┌────────────────────────────────────────────┐
   Stellar Horizon ──►    │  Chain Adapters (Go, one per chains row)   │
   EVM JSON-RPC   ──►     │  stream blocks → parse transfers →         │
   Solana RPC     ──►     │  normalize (addr/memo)                     │
                          └───────────────┬────────────────────────────┘
                                          ▼
        ┌──────────────┐   ┌──────────────────────────┐   ┌───────────────────┐
        │ Confirmation │   │  Ingester Core           │   │ Reorg Reconciler  │
        │ Poller       │◄──┤  route-resolve + insert  ├──►│ (EVM family)      │
        └──────┬───────┘   │  + cursor checkpoint     │   └─────────┬─────────┘
               │           └────────────┬─────────────┘             │
               ▼                        ▼                           ▼
        ┌─────────────────────────────────────────────────────────────────────┐
        │                    PostgreSQL  (schema_v3.sql)                      │
        │   constraints + triggers are the last line of defense (FRD [DB])    │
        └───────┬───────────────────┬───────────────────────────┬─────────────┘
                ▼                   ▼                           ▼
        ┌──────────────┐   ┌──────────────────┐        ┌──────────────────────┐
        │ Webhook      │   │ Merkle Batcher   │        │ Public API (REST)    │
        │ Dispatcher   │   │ + Anchorer (P1)  │        │ Admin API + Console  │
        └──────────────┘   └──────────────────┘        │  (audit middleware)  │
                                                       └──────────────────────┘
```

Every service is stateless; PostgreSQL holds all state including ingester cursors, so any worker can crash and resume (FR-ING-9). The division of labor is deliberate: the schema enforces invariants (`[DB]` requirements), services supply behavior (`[APP]`), and neither trusts the other to be bug-free.

## 2. The Database Contract

**What the database guarantees (services may rely on, must not re-implement):**
transfer identity/idempotency (T4), chain-consistency of account/route/asset references (T3, T3b), memo gating by `supports_memo` (T11), EVM address lowercasing backstop (T2), route/native-asset dedup incl. NULL cases (T1, T12b, T12c), lifecycle CHECKs on transfers/batches/cases (T5–T6b, T17), append-only audit (T16), RESTRICT-not-delete for routes/admins (T15, T18), `updated_at` maintenance (T8, T19b).

**What services must supply (the database cannot):**

1. Route resolution precedence — §5 (FR-ING-3).
2. Memo canonicalization: byte-exact, platform-chosen encodings, never case-folded (FR-RTE-4).
3. Atomic block processing: transfers + cursor in one transaction — §4 (FR-ING-9).
4. Reorg detection and orphan/re-mine orchestration — §4.1 (FR-REO-2 flow).
5. Confirmation counting and webhook enqueueing — §4.2, §8.
6. Merkle leaf serialization, tree building, anchoring — §7 (FR-MRK-3).
7. Audit entries on every admin mutation — §9 (FR-AUD-2).
8. Memo allocation for new routes — §6 (FR-RTE-4).

## 3. Chain Adapter Interface (Go)

One adapter per `chains` row; the core never contains chain-specific logic.

```go
// Transfer is one value-movement event: an ERC-20 log, a Stellar payment
// operation, a Solana instruction. Never a whole transaction.
type Transfer struct {
    TxHash       string  // adapter-canonical identity hash
    OuterTxHash  *string // envelope hash if wrapped (Stellar fee-bump outer)
    EventIndex   int     // log index / op index / instruction index
    From, To     string  // normalized per NormalizeAddress
    AssetRef     AssetRef
    AmountRaw    *big.Int // base units; up to uint256
    MemoType     *string  // nil when chain/tx has none
    Memo         *string  // canonical bytes-as-string; paired with MemoType
    BlockHeight  int64
    BlockHash    string   // required on reorg-prone chains (FR-REO-1)
}

type Block struct {
    Height    int64
    Hash      string
    Parent    string
    Transfers []Transfer // pre-filtered to monitored addresses where cheap
}

type ChainAdapter interface {
    // Blocks streams sequentially from height h; reconnects internally.
    Blocks(ctx context.Context, from int64) (<-chan Block, error)
    // NormalizeAddress: lowercase for evm; identity for strkey/base58.
    NormalizeAddress(addr string) string
    // CanonicalizeMemo enforces the platform encoding choices (e.g. hash
    // memos → base64, id memos → decimal string without leading zeros).
    CanonicalizeMemo(memoType, memo string) (string, string, error)
    // FinalityDepth returns chains.confirmations_required semantics.
    FinalityDepth() int
}
```

Adapter conformance tests mirror the smoke suite per chain: multi-transfer transactions (T4), address casing (T2/T10), memo capture (T13b), envelope hashes (T10), uint256 amounts (T7).

## 4. Ingestion Algorithm

Per block, one database transaction (FR-ING-9):

```sql
BEGIN;

-- for each transfer whose to_address matches a monitored account
-- (match via UNIQUE (chain_id, address) — the address is pre-normalized):
INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id,
    asset_id, tx_hash, event_index, outer_tx_hash, from_address, to_address,
    memo_type, memo, amount_raw, status, block_height, block_hash)
VALUES (...)
ON CONFLICT (chain_id, tx_hash, event_index) DO NOTHING;  -- FR-ING-1 idempotency

-- checkpoint (FR-CHN-4): heartbeat + resume point in the same commit
UPDATE chain_sync_status
SET last_processed_height = $height, last_processed_block_hash = $hash,
    sync_status = 'healthy', last_error = NULL
WHERE chain_id = $chain;

COMMIT;
```

Crash between blocks → resume from `last_processed_height + 1`; crash mid-block → the whole block replays and `ON CONFLICT` absorbs duplicates. `deposit_route_id` comes from §5 and may be NULL — **never skip the insert because routing failed** (FR-ING-2; verified T14).

Status at insert: `pending` when below `FinalityDepth()` (or mempool-seen, with NULL `block_height` — T6), `confirmed` when the adapter only emits finalized blocks (Stellar).

### 4.1 Reorg handling (EVM family)

On receiving block _h_ whose `Parent` ≠ stored hash at _h−1_:

1. Walk back to the fork point comparing stored hashes.
2. For each abandoned block hash _B_: `UPDATE transactions SET status='orphaned' WHERE chain_id=$1 AND block_hash=$B` — served by `idx_transactions_block_hash`; rows are never deleted (FR-REO-2).
3. Rewind the cursor to the fork point; rescan the canonical branch.
4. Re-mined transfers hit the same `(chain_id, tx_hash, event_index)` identity → `UPDATE ... SET status, block_height, block_hash, confirmations = 0` in place (exactly the T9 flow). Transfers not re-mined stay `orphaned`; if their inclusion later fails permanently, mark `failed`.

Never anchor un-final transfers (§7) and the orphan/re-mine cycle stays invisible to proofs.

### 4.2 Confirmation poller

```sql
-- per chain, each poll tick (partial index idx_transactions_pending):
UPDATE transactions t
SET confirmations = $tip - t.block_height + 1,
    status = CASE WHEN $tip - t.block_height + 1 >= $required
                  THEN 'confirmed' ELSE 'pending' END
WHERE t.chain_id = $chain AND t.status = 'pending' AND t.block_height IS NOT NULL
RETURNING t.id, (status = 'confirmed') AS just_confirmed;
```

Rows returning `just_confirmed` enqueue a `tx.confirmed` webhook (§8) in the same transaction.

## 5. Route Resolution (FR-ING-3)

Exact pair beats whole-account; no match means NULL — inside the block transaction:

```sql
SELECT id
FROM deposit_routes
WHERE monitored_account_id = $account AND active
  AND (memo IS NULL OR (memo_type = $memo_type AND memo = $memo))
ORDER BY (memo IS NULL)   -- exact pair (false) sorts before wildcard (true)
LIMIT 1;
```

When the incoming transfer has no memo, the pair predicate is NULL-filtered and only the whole-account route can match — correct by construction. Late resolution by ops is a plain `UPDATE transactions SET deposit_route_id = $route` (T14b) plus an audit entry.

## 6. Memo Allocation (FR-RTE-4)

Platform-assigned, per shared account, `memo_type = 'id'` with a monotonically increasing `uint64` rendered as a decimal string with no leading zeros:

1. `SELECT COALESCE(MAX(memo::numeric), 1000) + 1 FROM deposit_routes WHERE monitored_account_id = $a AND memo_type = 'id'` inside the route-creation transaction (or a per-account sequence table if creation QPS warrants it).
2. Insert the route; a concurrent collision loses on the uniqueness index (T12b) and retries with the next value.
3. Return `{address, memo_type, memo}` to the customer with explicit "include this memo exactly" instructions.

Never accept user-supplied memos in v1; never re-issue a memo whose route has history (RESTRICT makes reuse-after-delete impossible anyway — T15).

## 7. Merkle Batching & Anchoring (P1; FR-MRK-1..3)

**Membership:** only transfers at finality (`confirmed`, `confirmations ≥ confirmations_required`) that are credited to a customer (`deposit_route_id` set) join the open batch; the batcher stamps `merkle_batch_id` and increments `tx_count`.

**Leaf (deterministic, reorg-safe):**

```
leaf = SHA-256( chain.name || "|" || tx_hash || "|" || event_index || "|" ||
                from_address || "|" || to_address || "|" ||
                amount_raw || "|" || asset.id || "|" ||
                wallet.id || "|" || salt )             # UTF-8, no trailing sep
```

`wallet.id` is the customer credited. `salt` is 16 random bytes (hex) per transfer: every other field is public or guessable, so without it a sibling hash would let anyone test guesses about who was credited. Both are copied to `merkle_proofs` at close. Proofs from before migration 20 have neither and end at `asset.id`.

Block coordinates are deliberately excluded: a post-anchor re-mine changes `block_height`/`block_hash` but not the leaf, so issued proofs survive (FR-MRK-3). Interior nodes: `SHA-256(left || right)`; odd node promotes.

**Close:** compute root (64-char lowercase hex → `merkle_root`), set `status='closed'`, `closed_at=now()` — the lifecycle CHECK rejects a close without a root (T5). Write one `merkle_proofs` row per member: `proof_path = [{"hash": "<hex>", "position": "left"|"right"}, ...]` ordered leaf→root.

**Anchor:** submit the root on the anchor chain (proposal: a Stellar transaction carrying the root as `MEMO_HASH` — dogfoods our own memo machinery); on inclusion set `status='anchored'`, `anchor_chain_id`, `anchor_tx_hash`, `anchored_at` (CHECK-enforced), then enqueue `batch.settled` webhooks referencing the batch (FR-WHK-3).

**Verification path for customers:** recompute the leaf from API-returned fields, fold `proof_path`, compare to `merkle_root`, confirm the root on-chain at `anchor_tx_hash`.

## 8. Webhook Dispatcher (FR-WHK-1..4)

**Enqueue** (same transaction as the triggering state change): insert `webhook_events` with the full payload snapshot — retries must resend identical bytes even if the transfer changes later (FR-WHK-2).

```json
{
  "event_type": "tx.confirmed",
  "event_id": "5f0c…",
  "occurred_at": "2026-07-14T10:32:11Z",
  "data": {
    "transfer_id": "…",
    "chain": "stellar",
    "tx_hash": "…",
    "event_index": 0,
    "outer_tx_hash": null,
    "asset": { "symbol": "XLM", "decimals": 7 },
    "amount_raw": "25000000",
    "from": "GAAA…",
    "to": "GA7Q…",
    "memo_type": "id",
    "memo": "1001",
    "wallet_id": "…",
    "deposit_route_id": "…",
    "block_height": 5002,
    "confirmations": 1
  }
}
```

**Deliver:** worker claims due rows with `FOR UPDATE SKIP LOCKED` on the `idx_webhook_events_due` partial index (`delivery_status='pending' AND next_retry_at <= now() OR next_retry_at IS NULL`). Headers:

```
X-Inlet-Signature: t=<unix>, v1=HEX(HMAC-SHA256(signing_secret, t || "." || body))
```

Receivers must verify the HMAC and reject `|now − t| > 300s`. 2xx → `delivered` + `delivered_at`. Otherwise increment `retry_count`, set `last_attempted_at`, schedule `next_retry_at` per `1m, 5m, 30m, 2h, 12h`; after the 5th failure set `failed` (terminal; visible in `admin_v_webhook_health`, alert on `oldest_pending_at`).

## 9. API Surfaces

**Public API** (auth: `Authorization: Bearer <raw key>` → SHA-256 → `api_keys.key_hash` lookup; environment scoping from the key row):

| Method & path                                           | Purpose                                                  |
| ------------------------------------------------------- | -------------------------------------------------------- |
| `POST /v1/wallets` · `GET /v1/wallets/:id`              | customer wallet lifecycle                                |
| `POST /v1/wallets/:id/deposit-routes`                   | allocate route (§6); returns address + memo instructions |
| `GET /v1/deposit-routes/:id` · `DELETE …`               | inspect / deactivate (never hard-delete — FR-RTE-6)      |
| `GET /v1/transfers?wallet_id=&status=&memo=`            | list; filters ride the partial indexes                   |
| `GET /v1/transfers/:id` · `GET /v1/transfers/:id/proof` | detail; Merkle proof + anchor pointer (P1)               |
| `POST /v1/webhook-endpoints` · `GET/DELETE …`           | delivery targets; secret returned once                   |

Base-unit `amount_raw` is returned as a **string** (uint256 exceeds JSON number safety) alongside `decimals`.

**Admin API/console** (staff auth; entirely separate surface per FR-ADM-1): reconciliation queue + case actions, chain health, webhook health, customer/KYC management, chain halt/resume. **Audit middleware is non-optional:** every mutating handler runs inside a wrapper that writes the `admin_audit_log` row (actor from session, action string, entity ref, before/after diff, client IP) in the same DB transaction as the mutation — an unaudited admin write must be structurally impossible in the codebase, mirroring the DB's append-only guarantee (T16) with an app-side completeness guarantee.

## 10. Security Posture

- **API keys:** 32 random bytes, presented once as `inlet_sandbox_…` / `inlet_live_…`; only `SHA-256(raw)` stored. Rotation = create new + deactivate old.
- **Least-privilege DB roles:** `svc_ingester` (INSERT/UPDATE `transactions`, UPDATE `chain_sync_status`, SELECT registries), `svc_api` (customer-scoped CRUD, no admin tables), `svc_admin` (admin tables + resolve updates), `svc_webhook` (its queue only). No service role owns tables — which is what keeps `TRUNCATE admin_audit_log` impossible, completing the append-only story.
- **Watch-only invariant:** no key material, ever, anywhere in this system (PRD Non-Goal 1). Code review treats any private-key-shaped column or config as a severity-1 finding.
- **Webhook egress:** HTTPS only; deny private-range destination IPs (SSRF).

## 11. Environments, Migrations, CI

- **Migrations:** `schema_v3.sql` is migration `0001_baseline`; subsequent changes are forward-only numbered migrations (golang-migrate or equivalent). PostgreSQL **15+** is a hard floor (`UNIQUE NULLS NOT DISTINCT`); the pre-15 workaround exists in schema comments but is not CI-tested.
- **CI gate (mirrors this project's own loop):**

```bash
createdb inlet_ci
psql -v ON_ERROR_STOP=1 -q -d inlet_ci -f schema_v3.sql
psql -q -d inlet_ci -f smoke_tests.sql 2>&1 | tee out.log
grep -E "FAILED|ERROR" out.log && exit 1
test "$(grep -c ' OK: ' out.log)" -eq 36
```

- **RPC redundancy:** ≥ 2 providers per chain behind the adapter; failover flips `chains.rpc_endpoint` or in-process provider list, and sustained failure sets `sync_status='halted'` + `last_error`.

## 12. Runbook Stubs

Alerts are defined in `ops/alerts/inlet.rules.yml`; each links to its heading below. The `Halt a chain` and `Reorg storm` entries are not alert-driven and stay as bullets.

### Runbook: chain lagging

**Alert:** `InletChainLagging` (warning) fires when `admin_v_chain_health.cursor_age` is more than 5x the chain's `block_time_seconds` for one minute.

**Meaning:** the ingester has stopped committing blocks at the expected rate, so deposits are detected late. Nothing is lost: the cursor is the resume point, and restarting the ingester is always safe (FR-ING-9).

1. `GET /admin/chain-health` and read `sync_status`, `last_error` and `cursor_age_seconds` for the chain.
2. **`halted`:** someone halted it. `last_error` holds the reason, and `chain.halt` in `admin_audit_log` says who. If the halt was deliberate, this alert is expected; resume with `POST /admin/chains/{id}/resume` when the work is done.
3. **`lagging` with a `last_error`:** a block failed to process and is being retried from the persisted cursor (it is never skipped). Read the ingester logs for the cause.
4. **No error, cursor not moving:** look for `Stellar stream stalled` warnings (the 30s no-ledger watchdog). That points at the RPC provider or the network. Check the provider's status; restarting the ingester is safe.

**Resolved when:** `cursor_age_seconds` drops back under 5x block time. After an outage the backlog replays quickly and heights stay contiguous.

### Runbook: webhook backlog

**Alert:** `InletWebhookBacklog` (warning) fires when an active endpoint's oldest pending event (`oldest_pending_at`) is older than 1 hour.

**Meaning:** deliveries to that customer's endpoint keep failing. Retries back off at 1m, 5m, 30m, 2h and 12h; after the fifth failure an event becomes `failed` and terminal.

1. `GET /admin/webhook-health` and find the endpoint with the old `oldest_pending_at`. Usually it is one dead customer endpoint.
2. Check the dispatcher logs and the event's `failure_reason` (for example an SSRF policy refusal or a non-HTTPS URL, which fail terminally on the first attempt).
3. Contact the customer. If the endpoint is abandoned, deactivate it: customers can do it with `DELETE /v1/webhook-endpoints/{id}`. There is currently no staff-side endpoint for this, so a staff deactivation is a direct database update (tracked as a follow-up).

`failed` events are the customer's replay list. Events that are still pending on a deactivated endpoint are never claimed and are excluded from this alert.

### Runbook: reconciliation SLA

**Alert:** `InletReconciliationSLA` (page) fires when the oldest unrouted transfer with no assigned admin is older than 48 hours. Resolved and written-off cases are excluded.

**Meaning:** a deposit with an unknown or wrong memo is waiting for a human and has missed the SLA.

1. `GET /admin/reconciliation-queue` and pick the oldest item with no `assigned_admin_id`.
2. Open a case if there is none (`POST /admin/reconciliation-cases`), then assign an owner (`POST /admin/reconciliation-cases/{id}/assign`). Assigning stops the SLA clock for that item.
3. Finish it either by routing it to the right deposit route (`.../{id}/resolve`) or by writing it off with a note (`.../{id}/write-off`).

### Runbook: alerting pipeline

**Alert:** `InletMetricsStale` (page) fires when the metrics exporter has not completed a scrape recently, or its metrics are missing. While it fires, the three alerts above cannot fire.

1. Check the exporter container and its logs, and Prometheus's targets page for the `inlet-exporter` job.
2. From inside the network, `GET /metrics` on the exporter. A 500 means it cannot read a monitoring view.
3. Check database reachability and that the `svc_metrics` role still has `SELECT` on `admin_v_chain_health`, `admin_v_webhook_health` and `admin_v_reconciliation_queue`.

### Other procedures

- **RPC redundancy:** see the section above; sustained provider failure halts the chain and sets `last_error`.
- **Halt a chain:** `POST /admin/chains/{id}/halt` with a reason (ops/superadmin). Adapters stop at the next block boundary; resume with `POST /admin/chains/{id}/resume`. `chains.active=false` additionally hides the chain from provisioning.
- **Reorg storm (EVM):** expect `orphaned` spikes; T9 semantics mean no manual repair. Verify the re-mine rate and watch batcher exclusion of non-final rows.

## 13. Testing Strategy

Three layers: (1) the **schema smoke suite** (36 checks, CI gate above) proves every `[DB]` requirement on a live PostgreSQL; (2) **adapter conformance tests** per chain replay recorded fixtures through the `ChainAdapter` interface asserting the T2/T4/T7/T10/T13b behaviors end-to-end into a test DB; (3) **service tests** cover the `[APP]` contracts the DB can't see — routing precedence table-tests (§5), reorg walk-back (§4.1), webhook backoff/signature, merkle round-trip (build → prove → verify), and audit-middleware completeness (a mutating admin handler without an audit row fails the test suite by construction).
