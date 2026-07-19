# PRD — Chain-Agnostic Deposit Monitoring Platform

| | |
|---|---|
| **Working name** | Inlet (Wallet Service Provider) |
| **Status** | Draft for review |
| **Date** | July 14, 2026 |
| **Source of truth** | `schema_v3.sql` (v3.1) · `erd_v3.dbml` · `smoke_tests.sql` (36 checks) |
| **Companion docs** | `FRD.md` (functional requirements) · `IMPLEMENTATION.md` (engineering guide) |

---

## 1. Problem Statement

Businesses that accept cryptocurrency deposits — exchanges, payment processors, marketplaces, remittance apps — must each build and operate per-chain infrastructure: node connections, transaction parsing, confirmation tracking, reorg handling, and customer attribution. This work is undifferentiated, error-prone, and repeated at every company; the failure modes (missed deposits, mis-credited funds, silent losses on wrong-memo transfers) are direct financial losses and support burdens. Inlet provides deposit detection, customer attribution, verifiable settlement records, and delivery of events as a hosted, chain-agnostic API, so integrators write against one interface regardless of chain.

## 2. Goals

1. **Detect every deposit.** A transfer to a monitored address is recorded in the platform unconditionally — including transfers with wrong or missing routing information. Measured as: zero unrecorded deposits to monitored addresses in reconciliation audits.
2. **Attribute deposits automatically.** ≥ 99.5% of deposits to memo-enabled shared accounts are routed to the owning customer wallet with no human involvement.
3. **Make attribution trustworthy.** Attribution is a stored, audited fact that cannot silently change when configuration changes; settlement records are provable via Merkle proofs anchored on-chain.
4. **Deliver events reliably.** ≥ 99% of webhook events succeed on first attempt; ≥ 99.95% within 24 hours via retries.
5. **Give operators total visibility.** Ops can answer "is each chain healthy, what's stuck, who did what" from the admin surface alone, without querying production tables ad hoc.

## 3. Non-Goals

1. **Key custody, signing, or withdrawals.** The platform is watch-only by design — the schema contains no private key material anywhere. Outbound transfers (including refunds of written-off deposits) are a separate initiative with a categorically different security posture.
2. **Trading, exchange, or pricing.** We record base-unit amounts; valuation and conversion are the integrator's concern.
3. **Fiat on/off ramps.** Out of scope; partner integrations may come later.
4. **A time-series metrics store.** Operational metrics belong in Prometheus/Grafana; the database exposes OLTP-truth monitoring views only.
5. **Full RBAC for staff.** A four-role column (`superadmin | ops | support | read_only`) is sufficient for v1; RBAC tables are designed-for but not built (see P2).
6. **Case-insensitive or fuzzy memo matching.** Explicitly rejected: memo bytes are the identity on-chain. Typo tolerance belongs in the reconciliation UI as search, never in the matcher (decision record in `schema_v3.sql` comments).

## 4. Personas & User Stories

**Integration Developer** (customer org engineer building on the API)

- As an integration developer, I want to create a wallet and get a deposit address + memo for each of my end users, so that deposits are attributed to the right user automatically.
- As an integration developer, I want a webhook when a deposit is confirmed, so that I can credit my user without polling.
- As an integration developer, I want deposits that arrive with a wrong or missing memo to still be recorded and visible, so that my users' funds are never silently lost.
- As an integration developer, I want a deposit that arrives as the wrong asset (right memo) to still be attributed to my user, so that support cases resolve themselves.
- As an integration developer, I want to fetch a Merkle proof for any confirmed transfer, so that I can independently verify the platform's settlement record.
- As an integration developer, I want a sandbox environment with the same API surface, so that I can integrate without real funds.

**Platform Operations / Support** (staff)

- As an ops engineer, I want a per-chain health view showing cursor position, cursor age, and backlog, so that I know within minutes if an ingester is lagging or halted.
- As a support agent, I want to search transfers by memo, tx hash, or fee-bump outer hash, so that I can answer "I sent it, where is it?" in one lookup.
- As an ops engineer, I want a queue of unrouted deposits (oldest first) with case tracking, so that no wrong-memo deposit ages out unnoticed.
- As an ops engineer, I want to resolve a case by assigning the correct route or writing it off with a note, so that the queue reflects genuinely open work.
- As a compliance reviewer, I want an append-only log of every admin action with before/after detail, so that I can reconstruct exactly who changed what.

**End Depositor** (indirect — the customer's user)

- As an end depositor, I want my deposit credited even if I forgot the memo, once support identifies me — without a "your funds are gone" outcome.

## 5. Requirements

### P0 — Must have (v1 cannot ship without)

| # | Capability | Acceptance (detail in FRD) |
|---|---|---|
| P0-1 | Stellar ingestion: per-operation transfer records, fee-bump outer-hash capture, memo capture | FRD ING-1..9, ING-7; tests T4, T10, T13b |
| P0-2 | Memo-multiplexed routing on shared accounts + whole-account routes | FRD RTE-1..6; tests T12, T12b, T12c |
| P0-3 | Record-first ingestion: unrouted deposits recorded and queued, never dropped | FRD ING-2, REC-1; tests T14, T20 |
| P0-4 | Reconciliation workflow: cases, assignment, resolve/write-off with mandatory resolver | FRD REC-2..4; tests T17, T17b, T17c |
| P0-5 | Webhooks: `tx.confirmed`, `tx.failed`; snapshot payloads, HMAC signatures, scheduled retries | FRD WHK-1..4; test T20c |
| P0-6 | Public API: wallets, deposit routes, transfers, webhook endpoints; sandbox + production keys | FRD TEN-2; IMPLEMENTATION §9 |
| P0-7 | Admin layer: staff accounts, append-only audit log, monitoring views | FRD ADM-1, AUD-1..2, VIS-1..4; tests T16, T18, T20–T20d |
| P0-8 | Per-chain ingester cursor + health heartbeat | FRD CHN-4; tests T19, T19b |

### P1 — Should have (fast follows)

| # | Capability | Notes |
|---|---|---|
| P1-1 | EVM chain family (Ethereum, Polygon): ERC-20 multi-transfer parsing, address lowercasing, reorg orphan/re-mine machinery | Schema-ready today (tests T2, T3, T9); adapter work only |
| P1-2 | Merkle batching, on-chain anchoring, proof API (`batch.settled` webhooks) | Schema-ready (tests T5, T5b); batcher + anchorer services |
| P1-3 | Volume analytics surface for customers (per chain/asset) | Backed by `admin_v_daily_volume` pattern, customer-scoped |

### P2 — Future considerations (design for, don't build)

| # | Capability | Architectural insurance already in place |
|---|---|---|
| P2-1 | Solana (SVM) support | `chain_type` is open vocabulary; base58 case preservation already enforced |
| P2-2 | Stellar muxed (M...) address multiplexing as an alternative to memos | M-addresses fit `monitored_accounts.address` unchanged |
| P2-3 | Full RBAC | Replace `admin_users.role` column with role/permission tables |
| P2-4 | Customer suspension | Blocked on Open Question 1 |
| P2-5 | Outbound/refund rails | Contradicts watch-only non-goal; separate initiative |

## 6. Success Metrics

**Leading (evaluate weekly from launch)**

| Metric | Target | Measurement |
|---|---|---|
| Detection latency (on-chain confirmation → `confirmed` row) | p95 ≤ block time × 2 + 30s | ingester timestamps vs block timestamps |
| Auto-attribution rate on memo-enabled accounts | ≥ 99.5% | `1 − unrouted/total` per day, from `transactions` |
| Webhook first-attempt success | ≥ 99% | `admin_v_webhook_health` |
| Ingester cursor lag | p99 < `confirmations_required` + 2 blocks | `admin_v_chain_health.cursor_age` |

**Lagging (evaluate at 30/90 days)**

| Metric | Target | Measurement |
|---|---|---|
| Median reconciliation resolution time | < 24h | `reconciliation_cases.resolved_at − opened_at` |
| Integration time-to-first-sandbox-deposit | < 1 day | onboarding funnel |
| Support tickets per 1,000 deposits | downward trend after month 1 | support system |
| Webhook eventual delivery (≤ 24h) | ≥ 99.95% | `webhook_events` terminal states |

## 7. Open Questions

1. **Customer suspension semantics** — `users` has KYC states but no suspended state; what happens to routes, ingestion, and webhooks when a customer is suspended? *(Product; blocking for P2-4 only.)*
2. **Refund path for written-off deposits** — write-off records the decision, but returning funds requires outbound capability we've declared out of scope. Manual process? Partner custody? *(Product + Legal; non-blocking for v1.)*
3. **Per-asset crediting policy** — routes are deliberately asset-agnostic; do any customers need asset-scoped crediting for compliance, and if so is app-side policy sufficient? *(Product + Compliance; non-blocking.)*
4. **Anchor chain and batch cadence** — which chain carries Merkle anchors (proposal: Stellar `MEMO_HASH`), and how often do batches close? *(Engineering; blocking for P1-2 only.)*
5. **Memo allocation scheme** — proposal is per-account `uint64` sequence as `id` memos (IMPLEMENTATION §6); confirm no customer needs vanity/text memos in v1. *(Engineering + Product; non-blocking, default proposed.)*

## 8. Timeline Considerations

Phasing follows the chain-registry design — a chain launches by adding a `chains` row plus a Go adapter, so phases are adapter-bounded:

- **Phase 1 (v1 / P0):** Stellar end-to-end — ingestion, memo routing, reconciliation, webhooks, admin. Stellar first because instant finality removes reorg complexity from the critical path while exercising the hardest routing logic (memos, fee-bumps, multi-operation transactions).
- **Phase 2 (P1):** EVM adapters + Merkle anchoring. The schema's reorg machinery (`block_hash`, `orphaned`, re-mine-in-place) and batch lifecycle are already built and tested; this phase is service code.
- **Phase 3 (P2):** Solana adapter, muxed-address option, RBAC — sequenced by demand.

Dependency note: nothing here depends on external teams; the single hard external dependency is reliable RPC/Horizon access per chain (mitigation: provider redundancy, tracked in IMPLEMENTATION §11).
