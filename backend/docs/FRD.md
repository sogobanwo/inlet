# FRD — Chain-Agnostic Deposit Monitoring Platform

| | |
|---|---|
| **Status** | Draft for review |
| **Date** | July 14, 2026 |
| **Authoritative schema** | `schema_v3.sql` (v3.1, PostgreSQL 15+) |
| **Verification suite** | `smoke_tests.sql` — 36 executable checks (T1–T20d) |
| **Companion docs** | `PRD.md` · `IMPLEMENTATION.md` |

**How to read this document.** Each requirement carries an enforcement tag and, where possible, an executable verification:

- **[DB]** — enforced by the database itself (constraint, trigger, index). Application bugs cannot violate it.
- **[APP]** — application responsibility; the database cannot express it. Implementation contract in `IMPLEMENTATION.md`.
- **[DB+APP]** — database enforces the invariant; application supplies the behavior around it.
- **Verified:** T-numbers refer to `smoke_tests.sql`, which runs against a live PostgreSQL in CI. Requirements marked *app-level* need service-layer tests.

---

## Module TEN — Tenancy & Access

**FR-TEN-1 [DB]** Customer organizations are identified by unique email and carry a KYC lifecycle restricted to `pending | verified | rejected`.
Enforced by: `users.email UNIQUE`, `kyc_status CHECK`.

**FR-TEN-2 [DB+APP]** API keys are stored as hashes only; the raw key is shown once at creation and never persisted. Keys are scoped `sandbox | production` and are deactivated, never edited into new keys. Key lookup is by hash.
Enforced by: `api_keys.key_hash UNIQUE NOT NULL` (doubles as the auth lookup index), `environment CHECK`. Hashing scheme: IMPLEMENTATION §10.

**FR-TEN-3 [APP]** Any staff-initiated change to a customer's KYC status writes an `admin_audit_log` entry with before/after detail (see FR-AUD-2).

## Module CHN — Chain Registry & Sync

**FR-CHN-1 [DB+APP]** A chain is onboarded by inserting a `chains` row and deploying a matching Go adapter. `chain_type` is an open vocabulary (`classic-ledger | evm | svm | ...`) deliberately without a CHECK, so new families don't require schema migrations.

**FR-CHN-2 [DB]** `confirmations_required ≥ 1` per chain; a transfer is `confirmed` only at or beyond this depth.
Enforced by: CHECK on `chains.confirmations_required`.

**FR-CHN-3 [DB]** Memos may only be recorded against chains whose registry row sets `supports_memo` — on both routes and transfers. This is a cross-table rule a CHECK cannot express; a trigger raises `check_violation`.
Enforced by: `enforce_chain_rules()` trigger. **Verified: T11.**

**FR-CHN-4 [DB+APP]** Each chain has exactly one ingester cursor row (`chain_sync_status`, PK = FK to `chains`) recording last processed height/hash and a health state `healthy | lagging | halted`. The adapter updates it after every processed block (atomically with that block's inserts — FR-ING-9), making `updated_at` a liveness heartbeat.
Enforced by: PK uniqueness; `updated_at` trigger. **Verified: T19, T19b.**

## Module AST — Asset Registry

**FR-AST-1 [DB]** Assets are chain-scoped; the same symbol may exist on multiple chains with different contract/issuer and decimals. Exactly one native asset (`contract_or_issuer IS NULL`) may exist per (chain, symbol) — plain UNIQUE would allow unlimited NULL duplicates.
Enforced by: `UNIQUE NULLS NOT DISTINCT (chain_id, symbol, contract_or_issuer)`. **Verified: T1.**

**FR-AST-2 [DB+APP]** Every asset declares explicit `decimals` (no default). All stored amounts are raw base units; conversion to display units happens only at API/UI edges.

## Module ACC — Account Monitoring (physical layer)

**FR-ACC-1 [DB]** One `monitored_accounts` row per on-chain address the platform scans, unique per chain; this uniqueness index is also the ingester's address-match path.
Enforced by: `UNIQUE (chain_id, address)`.

**FR-ACC-2 [DB+APP]** EVM addresses are stored in canonical lowercase (EIP-55 casing is display-only checksum); Solana base58 and Stellar strkeys pass through byte-exact. Adapters normalize; a database trigger backstops so one adapter bug cannot split an address into two identities.
Enforced by: `enforce_chain_rules()` trigger. **Verified: T2 (EVM lowered), T10 (strkey preserved).**

## Module RTE — Deposit Routing (logical layer)

**FR-RTE-1 [DB]** A route with `memo IS NULL` is a whole-account route: everything arriving at the account belongs to one wallet. At most one whole-account route may exist per account.
Enforced by: `UNIQUE NULLS NOT DISTINCT (monitored_account_id, memo_type, memo)`. **Verified: T12c.**

**FR-RTE-2 [DB]** A route with a memo claims exactly the pair `(memo_type, memo)` on a shared account; many wallets may hold distinct memo claims on one account; a given pair may be claimed once.
Enforced by: same uniqueness index. **Verified: T12 (sharing), T12b (duplicate claim rejected).**

**FR-RTE-3 [DB]** `memo` and `memo_type` are both set or both NULL, on routes and on transfers. `memo_type` is part of the identity because Stellar text memo `"1001"` and id memo `1001` are different memos that stringify identically.
Enforced by: CHECK on both tables. **Verified: T13.**

**FR-RTE-4 [APP]** Memos are platform-assigned (allocator in IMPLEMENTATION §6); end users never invent them. Matching is byte-exact string comparison: adapters canonicalize encodings (hash memos: one of base64/hex, chosen once) and never case-fold. *App-level; decision record in schema comments and PRD Non-Goal 6.*

**FR-RTE-5 [DB]** A route's account must live on the route's own chain.
Enforced by: composite FK `(monitored_account_id, chain_id) → monitored_accounts (id, chain_id)`.

**FR-RTE-6 [DB]** Routes with deposit history cannot be hard-deleted (attribution history must remain resolvable); off-boarding is `active = false`. This intentionally also blocks hard-deleting wallets with history.
Enforced by: `transactions → deposit_routes` FK `ON DELETE RESTRICT`. **Verified: T15, T15b.**

## Module ING — Ingestion & Transfers

**FR-ING-1 [DB]** One row per **transfer event**, not per on-chain transaction; identity is `(chain_id, tx_hash, event_index)` where `event_index` is the log/operation/instruction index. Re-processing a block is idempotent by insert-on-conflict against this key.
Enforced by: UNIQUE constraint. **Verified: T4.**

**FR-ING-2 [DB]** Record-first: every transfer to a monitored account is recorded unconditionally (`monitored_account_id NOT NULL`); attribution (`deposit_route_id`) is nullable. NULL means unrouted and *is* the reconciliation queue — no catch-all rows, no dropped funds.
Enforced by: nullability design + composite FKs. **Verified: T14.**

**FR-ING-3 [APP]** Route resolution precedence at ingest: exact `(memo_type, memo)` match → whole-account route → NULL. Given a deposit whose memo matches no route, when the ingester processes it, then the row is inserted with `deposit_route_id NULL` and appears in the queue view. *App-level; SQL contract in IMPLEMENTATION §5.* **Queue behavior verified: T13b (exact match), T14 (no match).**

**FR-ING-4 [DB]** Amounts are raw base units in `NUMERIC(78,0)`, covering the full uint256 range — a junk token with absurd supply cannot overflow an insert.
Enforced by: column type + `CHECK (amount_raw >= 0)`. **Verified: T7 (2²⁵⁶−1 stored).**

**FR-ING-5 [DB]** Transfer lifecycle: `pending → confirmed | failed` (plus `orphaned`, FR-REO-2). A mempool-seen transfer may have no block yet; a `confirmed` transfer must reference one.
Enforced by: status CHECK; `CHECK (status <> 'confirmed' OR block_height IS NOT NULL)`. **Verified: T6, T6b.**

**FR-ING-6 [DB]** The transfer stores the memo **as delivered on-chain**, even when it matches no route — that mismatch is what reconciliation needs to see. Memos are searchable per chain.
Enforced by: memo columns + pairing CHECK + partial index `idx_transactions_memo`. **Verified: T13b, T14.**

**FR-ING-7 [DB]** Enveloped transfers carry both hashes: `tx_hash` is the adapter-canonical identity; `outer_tx_hash` stores the wrapper (Stellar fee-bump outer hash; pattern generalizes to e.g. ERC-4337 bundles). Searchable by either.
Enforced by: column + partial index. **Verified: T10.**

**FR-ING-8 [DB]** A transfer's account, route (when set), and asset must all belong to the transfer's own chain — the "Ethereum tx pointing at a Stellar asset" bug class is impossible at the database layer. The route FK is MATCH SIMPLE: skipped while unrouted.
Enforced by: three composite FKs sharing `chain_id`. **Verified: T3, T3b.**

**FR-ING-9 [APP]** A block's transfer inserts and the cursor advance (`chain_sync_status`) commit in one database transaction, so a crash resumes at the last fully-processed block and idempotency (FR-ING-1) absorbs replays. *App-level; IMPLEMENTATION §4.*

## Module REO — Reorganization Handling

**FR-REO-1 [DB+APP]** On reorg-prone chains the adapter always records `block_hash`; height alone cannot detect a reorg (fork B can place a different block at the same height). Instant-finality chains may omit it.

**FR-REO-2 [DB]** Reorg flow preserves audit trail: affected rows are marked `orphaned` (never deleted), then updated in place when re-mined under the same `(chain_id, tx_hash, event_index)` identity at the new height/hash.
Enforced by: `orphaned` in status CHECK; identity uniqueness; partial index `idx_transactions_block_hash` serves "which rows sat in orphaned block X". **Verified: T9.**

## Module REC — Reconciliation

**FR-REC-1 [DB]** The unrouted queue is exactly `deposit_route_id IS NULL`, served oldest-first by partial index `idx_transactions_unrouted` and exposed with full context (chain, address, asset, memo, age, case status) via `admin_v_reconciliation_queue`. **Verified: T14, T20.**

**FR-REC-2 [DB]** At most one reconciliation case per transfer; terminal states (`resolved | written_off`) require `resolved_at` and `resolved_by_admin_id`.
Enforced by: `UNIQUE (transaction_id)`; terminal-state CHECK. **Verified: T17c, T17, T17b.**

**FR-REC-3 [DB+APP]** Two legitimate resolutions: assign the correct route (transfer leaves the queue — **verified: T14b**), or write off with a note (transfer never routes; case records why). Written-off transfers remain queryable and provable.

**FR-REC-4 [APP]** Every case mutation (open, assign, resolve, write off) writes an audit entry (FR-AUD-2).

## Module MRK — Merkle Batching & Anchoring

**FR-MRK-1 [DB]** Batch lifecycle `open → closed → anchored` with invariants: a non-open batch must have a `merkle_root`; an anchored batch must record where (`anchor_chain_id`, `anchor_tx_hash`).
Enforced by: status CHECK + two lifecycle CHECKs. **Verified: T5, T5b.**

**FR-MRK-2 [DB]** Exactly one proof per transfer; `proof_path` is a JSONB array of sibling hashes with left/right positions.
Enforced by: `merkle_proofs.transaction_id UNIQUE`.

**FR-MRK-3 [APP]** Leaf serialization is deterministic and excludes block coordinates, so a post-anchor reorg re-mine (same identity, new block) does not invalidate issued proofs. Only transfers at finality enter batches. *App-level; exact byte layout in IMPLEMENTATION §7.*

## Module WHK — Webhooks

**FR-WHK-1 [DB]** Customers register endpoints with a per-endpoint `signing_secret`; deliveries are HMAC-signed (IMPLEMENTATION §8).

**FR-WHK-2 [DB]** The event payload is snapshotted as JSONB at enqueue time; retries resend byte-identical bodies regardless of later state changes.
Enforced by: `webhook_events.payload NOT NULL` design.

**FR-WHK-3 [DB]** Event types: `tx.confirmed | tx.failed | batch.settled`; transfer events reference the transfer, batch events reference the batch (both survive as SET NULL if the referent is removed).

**FR-WHK-4 [DB+APP]** Delivery lifecycle `pending → delivered | failed` with `retry_count`, `next_retry_at`, `last_attempted_at`; the retry worker scans only due pending rows via partial index `idx_webhook_events_due`. Backoff schedule and terminal-failure threshold: IMPLEMENTATION §8. **Health surfaced/verified: T20c.**

## Module ADM/AUD — Administration & Audit

**FR-ADM-1 [DB]** Platform staff live in `admin_users`, a table deliberately separate from customer `users`: separate auth surface, no privilege flag reachable from customer rows. Roles: `superadmin | ops | support | read_only` (CHECK). Staff with history are deactivated, never deleted.
Enforced by: role CHECK; RESTRICT FKs from audit log and cases. **Verified: T18, T18b.**

**FR-AUD-1 [DB]** The audit log is append-only — UPDATE and DELETE are blocked by trigger (`triggered_action_exception`); the polymorphic target `(entity_type, entity_id)` deliberately has **no FK** so entries survive deletion of what they describe; an `entity_id` requires an `entity_type`.
Enforced by: `forbid_audit_mutation()` trigger; CHECK. **Verified: T16, T16b.**

**FR-AUD-2 [APP]** Every admin-service mutation writes exactly one audit entry (actor, action, target, before/after `detail`, `ip_address`) in the same request path. Automated jobs use a seeded `system` actor so `admin_user_id` stays NOT NULL. *App-level; middleware contract in IMPLEMENTATION §9.*

## Module VIS — Monitoring Views

**FR-VIS-1 [DB]** `admin_v_reconciliation_queue`: all unrouted transfers, oldest first, with account, asset, memo, age, and case status. **Verified: T20.**
**FR-VIS-2 [DB]** `admin_v_chain_health`: one row per chain — cursor position/age, sync status, last error, live pending and unrouted backlog counts (rides the partial indexes). **Verified: T20b.**
**FR-VIS-3 [DB]** `admin_v_webhook_health`: per-endpoint pending/failed/delivered counts and oldest stuck delivery. **Verified: T20c.**
**FR-VIS-4 [DB]** `admin_v_daily_volume`: trailing-24h confirmed count and base-unit volume per (chain, asset). **Verified: T20d.**

---

## Traceability Matrix

| Requirement | Schema construct | Test |
|---|---|---|
| FR-AST-1 | `assets` UNIQUE NULLS NOT DISTINCT | T1 |
| FR-ACC-2 | `enforce_chain_rules()` — EVM lowering | T2, T10 |
| FR-ING-8 | composite FKs (asset / account / route × chain) | T3, T3b |
| FR-ING-1 | UNIQUE (chain_id, tx_hash, event_index) | T4 |
| FR-MRK-1 | batch lifecycle CHECKs | T5, T5b |
| FR-ING-5 | confirmed ⇒ block_height CHECK | T6, T6b |
| FR-ING-4 | NUMERIC(78,0) + amount CHECK | T7 |
| (hygiene) | `set_updated_at()` triggers | T8, T19b |
| FR-REO-2 | `orphaned` status, identity-preserving re-mine | T9 |
| FR-ING-7 | `outer_tx_hash` + partial index | T10 |
| FR-CHN-3 | supports_memo trigger gate | T11 |
| FR-RTE-1/2 | route uniqueness (NULLS NOT DISTINCT) | T12, T12b, T12c |
| FR-RTE-3 / FR-ING-6 | memo pairing CHECKs | T13, T13b |
| FR-ING-2 / FR-REC-1 | nullable route + unrouted partial index | T14, T14b, T20 |
| FR-RTE-6 | route FK ON DELETE RESTRICT | T15, T15b |
| FR-AUD-1 | append-only trigger + FK-free target | T16, T16b |
| FR-REC-2/3 | case uniqueness + terminal CHECK | T17, T17b, T17c |
| FR-ADM-1 | admin RESTRICT / deactivate | T18, T18b |
| FR-CHN-4 | cursor PK=FK + heartbeat | T19, T19b |
| FR-VIS-1..4 | four `admin_v_*` views | T20–T20d |

Non-functional requirements (performance envelopes, security posture, availability) are specified in `IMPLEMENTATION.md` §§10–12 rather than duplicated here.
