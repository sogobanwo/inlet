# Discovery Document: Outbound & Refund Rails Strategy

## Status
Discovery / Recommendations

## Date
2026-11-21

## Context & Problem Statement
Inlet is fundamentally a **watch-only deposit detection and attribution platform** (PRD §1.2 Non-Goals):
> *"The platform is watch-only by design — the schema contains no private key material anywhere. Outbound transfers (including refunds of written-off deposits) are a separate initiative with a categorically different security posture."*

However, in real-world operations, deposits arrive that cannot be credited or routed:
* Missing or malformed memos from unverified senders.
* Unsupported or unlisted assets deposited to monitored addresses.
* Deposits sent by sanctioned or suspended entities.
* Reconciliation cases that ops staff mark as `written_off` (T17).

Customers and senders frequently demand the return (refund) of these stranded assets. Today, the platform writes off the transfer with an immutable reason and audit record, but provides no rail to return funds.

This discovery document evaluates options, architectural separation, custody postures, and specifies what this repository can safely expose without violating its core security boundary.

---

## The Absolute Boundary: Zero Private Key Material
> **EXPLICIT SECURITY INVARIANT:**
> No cryptographic private keys, transaction signing code, withdrawal endpoints, keystores, HSM connections, or custody authorization tokens shall EVER enter this codebase.

Violating this invariant would fundamentally change the threat model, compliance classification, SOC2 trust criteria, and operational risk profile of Inlet:
* An attacker compromising the Inlet application container or database can only read deposit data, never drain custodial reserves.
* Introducing key custody turns an information service into a high-value asset target requiring hardware HSMs, multi-party computation (MPC), dual-control authorization quorums, and hot/cold wallet segregation.

---

## Evaluated Outbound & Custody Architecture Options

### Option 1: Manual Operations Payouts (Current Baseline)
* **How it works:** Ops staff view written-off cases in the admin console. A designated custodial officer manually initiates a return payment through the primary custodian's external web console (e.g., Fireblocks / BitGo / Coinbase Custody) using hardware 2FA / quorum approval.
* **Pros:** Zero engineering effort in Inlet; zero attack surface.
* **Cons:** Labor-intensive, slow SLA (24-72 hours), error-prone copy-pasting of destination addresses and amounts.

### Option 2: Air-Gapped Dedicated Outbound Service / Sidecar
* **How it works:** A completely independent service (`inlet-outbound` / `disbursement-engine`) deployed in a strictly isolated, hardened VPC network with access to custodial signing APIs (Fireblocks / Copper / Qredo / KMS).
* **Interface:** Reads from an exported read-only refund queue published by Inlet.
* **Pros:** Complete blast-radius isolation; Inlet remains watch-only; disbursement policy and multi-sig approval happen independently.
* **Cons:** Requires a dedicated microservice infrastructure and separate operational runbooks.

### Option 3: Direct Webhook / Event Stream to Partner Custody
* **How it works:** When a case is resolved as `refund_authorized`, an event (`transfer.refund_requested`) is streamed to a webhook endpoint or message queue consumed directly by the institutional custody partner's automated workflow engine.
* **Pros:** Near real-time turnaround; zero key management by engineering staff; full auditability via institutional custodian logs.
* **Cons:** Dependent on custody vendor capabilities and webhook integration.

---

## What This Repository Exposes: The Read-Only Refund Queue

To support external refund execution safely, Inlet should expose a **read-only, audited refund queue view** without signing capabilities:

### 1. Workflow Transition in Reconciliation Cases
When ops staff resolve an unrouted or stranded transfer, add a new status to `reconciliation_cases`:
* Status vocabulary: `'open' | 'investigating' | 'resolved' | 'written_off' | 'refund_pending' | 'refunded'`
* `refund_destination_address`: The verified sender address (or customer-confirmed return address).
* `refund_tx_hash`: The transaction hash of the return payment (populated post-payout for audit trail).

### 2. Read-Only Admin View (`admin_v_refund_queue`)
```sql
CREATE VIEW admin_v_refund_queue AS
SELECT rc.id AS case_id,
       t.id  AS transaction_id,
       c.name AS chain,
       a.symbol,
       a.decimals,
       t.amount_raw,
       t.from_address AS detected_sender_address,
       rc.refund_destination_address,
       rc.status,
       rc.created_at,
       rc.assigned_admin_id
FROM reconciliation_cases rc
JOIN transactions t ON t.id = rc.transaction_id
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE rc.status = 'refund_pending';
```

### 3. External Ingestion Contract
External payout systems can poll `GET /admin/refund-queue` (scoped to `superadmin`/`ops` with audit middleware) or subscribe to `refund.requested` webhooks to ingest payment instructions. Once the refund confirms on-chain:
* The external system calls `POST /admin/reconciliation-cases/:id/confirm-refund` with `{ "refund_tx_hash": "..." }`, which logs an audit entry and moves the case to `refunded`.

---

## Recommendation & Next Steps
1. **Maintain Invariant:** Reaffirm the watch-only stance; strictly forbid signing code in `inlet`.
2. **Phase 1 Implementation:** Extend `reconciliation_cases` and create `admin_v_refund_queue` to structure refund data cleanly for staff.
3. **Phase 2 Implementation:** Author a separate specification for `inlet-outbound` operating across air-gapped custody rails.
