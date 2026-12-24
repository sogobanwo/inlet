# ADR 0002: Anchor Chain Selection & Batch Cadence Strategy

## Status
Accepted

## Date
2026-11-21

## Context & Problem Statement
To make customer attribution and settlement records cryptographically provable and tamper-evident (PRD §3, FR-MRK-1..3, IMPLEMENTATION §7), the platform aggregates final confirmed deposit transfers across all monitored chains into Merkle trees and anchors the batch Merkle root on-chain.

We need to resolve PRD Open Question 4:
1. Which blockchain should carry the platform's anchor transactions?
2. What format/mechanism should be used to embed the 32-byte Merkle root?
3. What is the batch close and anchoring cadence?

## Decision Drivers
- **Cost Efficiency:** Anchoring transactions are overhead paid by the platform. Low fee predictability is essential under variable batch cadences.
- **Settlement Speed & Finality:** Anchoring requires deterministic, fast finality (under 10 seconds) so that customers can verify settlement proofs without waiting hours for deep probabilistic confirmation.
- **Dogfooding & Code Reuse:** The platform already monitors Stellar deposits, parses Stellar transactions, handles envelopes/fee-bumps, and manages memo types (`text`, `id`, `hash`). Dogfooding our own memo handling infrastructure validates our architecture internally.
- **Public Auditability:** The 32-byte hash must be natively readable on public block explorers and public APIs without requiring custom smart contract ABI decoding.

## Decision Outcome
1. **Anchor Chain: Stellar Network**
   - Stellar provides rapid single-ledger finality (~5 seconds), negligible transaction fees (<0.0001 XLM / fractions of a cent), and native memo support.
2. **Anchor Payload: `MEMO_HASH`**
   - The 32-byte SHA-256 Merkle root is recorded directly in a standard Stellar transaction's `MEMO_HASH` field.
   - This directly dogfoods our memo ingestion machinery (FR-MRK-3, IMPLEMENTATION §7).
   - Any external verifier or auditor can independently inspect the transaction on Horizon or any public Stellar explorer to verify that `transaction.memo_hash` exactly matches `merkle_batches.merkle_root`.
3. **Batch Cadence:**
   - **Threshold-driven:** Whenever an open batch reaches `maxBatchSize` (default: 100 transfers), it closes and anchors immediately.
   - **Time-driven:** A background ticker checks the open batch periodically (default: every 15 minutes). If an open batch contains $\ge 1$ transfer and has been open longer than the timeout window, it closes and anchors.
   - This ensures customers receive timely settlement proofs during quiet periods while handling burst traffic smoothly.

## Invariants & Database Enforcement
- The database enforces lifecycle invariants via constraints (`migrations/000001_baseline.sql`):
  - A batch cannot transition out of `open` without a valid `merkle_root` (smoke tests T5, T5b).
  - A batch cannot transition to `anchored` without both `anchor_chain_id` and `anchor_tx_hash`.
  - Every batch member receives exactly one proof row enforced by `UNIQUE(transaction_id)`.
  - On transition to `anchored`, `batch.settled` webhook events are enqueued referencing `merkle_batch_id` (FR-WHK-3).
