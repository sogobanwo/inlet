# ADR 0005: Customer Suspension Semantics & Ingestion Behavior Matrix

## Status
Accepted

## Date
2026-11-21

## Context & Problem Statement
Inlet currently tracks customer identity and compliance in `users` (`kyc_status IN ('pending', 'verified', 'rejected')`). As highlighted in PRD Open Question 1 (Issue #42 / P2-4), we must define platform behavior when an active customer organization is **suspended** (due to sanctions flags, terms-of-service violations, fraud investigations, or delinquency).

Specifically, what happens to:
1. **On-chain Ingestion:** Deposits arriving at monitored custodial accounts referencing the suspended customer's assigned deposit route or memo.
2. **Deposit Routes:** Active routes assigned to the customer.
3. **Webhooks:** Delivery of events to the customer's configured webhook endpoints.
4. **Public API Access:** Requests issued with the customer's API keys.
5. **Reconciliation & Operations:** How ops staff inspect and handle suspended transfers.

---

## Architectural Decision & Invariants

### 1. The Record-First Invariant Is Non-Negotiable
* **Core Rule:** Physical facts on blockchain ledgers cannot be un-happened. If an on-chain transfer arrives at a monitored account, the ingester **MUST RECORD IT** unconditionally (FR-ING-2).
* **Suspended Attribution Policy:**
  * When a deposit arrives on-chain matching an active route owned by a suspended customer, the ingester inserts the row into `transactions` with `deposit_route_id` resolved (preserving historical provenance and attribution).
  * However, downstream crediting, balance updates, and automated notifications are frozen.

### 2. Suspension Behavior Matrix

| Surface / Component | Normal Active State (`active`) | Suspended State (`suspended`) | Rationale / Invariant |
| :--- | :--- | :--- | :--- |
| **Ingester (Block Processing)** | Normal route match; inserts `transactions` row. | **Recorded as normal**: inserts `transactions` row linked to `deposit_route_id`. | **Record-first:** The ledger event is an audited fact that must never be dropped. |
| **Confirmation Poller & Crediting** | Marches confirmations; flips `pending -> confirmed`; enqueues `tx.confirmed` webhooks. | Advances confirmations to maintain accurate depth; status transitions to `confirmed`. **Webhooks suppressed** or held. | Blockchain state remains factual; automated customer credit notifications are silenced. |
| **Deposit Routes (`deposit_routes`)** | Active for new deposits. Can allocate new routes. | Existing routes remain valid on-chain to capture incoming funds; **new route allocation is blocked** (`403 Forbidden`). | Prevents new onboarding while maintaining attribution for existing instructions. |
| **Customer REST API (`/v1/*`)** | Full read/write based on API key permissions. | **Read-Only or Blocked**: Mutating calls (`POST`, `DELETE`) return `403 Forbidden` (`{"error": "customer_suspended"}`). `GET` queries are restricted or disabled. | Prevents suspended customers from provisioning routes, endpoints, or wallets. |
| **Webhook Dispatcher** | Events delivered to active customer endpoints. | **Frozen**: `webhook_events` are not dispatched to external URLs while suspended. | Prevents automated customer systems from auto-crediting or releasing goods. |
| **Reconciliation Queue & Cases** | Standard SLA for unrouted deposits. | Staff can view deposits with a dedicated `[SUSPENDED]` badge; resolution actions require ops/superadmin override. | Full administrative visibility. |

---

## Database Schema & Status Model

### 1. User Status Column
Rather than overloading `kyc_status` (which strictly tracks identity verification stage), `users` adds an explicit `status` column:
```sql
ALTER TABLE users ADD COLUMN status VARCHAR(20) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active', 'suspended', 'closed'));
```

### 2. State Transitions & Audit Logging
* **Transition Path:** `active <-> suspended`, `active -> closed`, `suspended -> closed`.
* **Audit Enforcement:** Every suspension or reinstatement is an atomic admin mutation via `AdminMutationTx`:
  ```sql
  action = 'customer.suspend' | 'customer.unsuspend'
  entity_type = 'users'
  entity_id = <user_id>
  detail = {"before": {"status": "active"}, "after": {"status": "suspended"}, "reason": "Sanctions screening alert #492"}
  ```

### 3. API Key Authentication Enforcement
In `APIKeyLookup` (or auth middleware):
```sql
SELECT u.id AS user_id, u.status AS user_status, ak.environment
FROM api_keys ak
JOIN users u ON u.id = ak.user_id
WHERE ak.key_hash = $1 AND ak.active;
```
If `u.status = 'suspended'`, write endpoints reject immediately with `403 Forbidden`.

---

## Decision Outcome
This matrix provides unambiguous product and engineering guidance. Implementation follows the existing `AdminMutationTx` and `SetCustomerKYCStatus` patterns, audited with before/after diffs in PostgreSQL.
