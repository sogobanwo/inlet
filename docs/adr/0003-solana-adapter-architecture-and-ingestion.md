# ADR 0003: Solana (SVM) Chain Adapter Architecture & Ingestion Strategy

## Status
Proposed (Spike Evaluation)

## Date
2026-11-21

## Context & Problem Statement
Inlet's architecture is chain-agnostic: chain adapters stream blocks, extract individual transfer events, and map them into the canonical schema (`transactions`, `chains`, `assets`, `deposit_routes`). Following EVM and Stellar support, issue #39 (PRD P2-1) explores extending support to the Solana Virtual Machine (SVM).

Solana exhibits unique runtime and ledger semantics that differ markedly from EVM and Stellar:
1. **Instruction vs Transaction Level:** A single Solana transaction executes an array of compiled instructions, each invoking a program (e.g. System Program, SPL Token, SPL Memo).
2. **Slots vs Block Height:** Solana advances slots every ~400ms. Slots can be skipped by leader schedule without producing a block. Blocks exist only for confirmed slots.
3. **Commitment / Finality:** Solana offers three commitment tiers: `processed`, `confirmed` (supermajority voting, ~400-800ms), and `finalized` (rooted by 31+ confirmed blocks, ~12-15 seconds).
4. **Base58 Case Preservation:** Solana pubkeys and signatures are Base58 strings (case-sensitive).
5. **SPL Memo Program:** Memos are recorded via dedicated instructions directed to the Memo program (`MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr`).

This document defines the architecture, data mapping, and effort estimate for the SVM adapter.

---

## Technical Design & Decision Drivers

### 1. Slot Semantics vs `block_height`
* **Solana Ledger Dynamics:**
  * Solana transactions reference `slot` (the ledger progression unit) and `blockhash`.
  * In the RPC response (`getBlock`), Solana provides both `blockHeight` (the monotonic count of non-empty blocks produced) and `parentSlot`.
* **Platform Mapping:**
  * `block_height`: Mapped to Solana's `slot` (or `blockHeight`). In Solana ecosystem tracking, slot is the universal identifier used across RPCs and block explorers (Solscan, SolanaFM). We map `slot` to `block_height` and store the block's `blockhash` in `block_hash`.
  * **Skipped Slots:** When polling or streaming `getBlock(slot)`, skipped slots return RPC error `-32007: Slot was skipped`. The adapter must handle skipped slots transparently by advancing the cursor without logging errors or halting sync.

### 2. Finality & Reorg Model (`confirmed` vs `finalized`)
* **Confirmation Thresholds:**
  * `confirmed` (optimistic confirmation): Supermajority cluster votes. Subject to very rare forks/reorgs before rooting.
  * `finalized` (rooted): Cannot be rolled back (similar to finalized EVM epochs or Stellar ledgers).
* **Ingester Configuration:**
  * Streaming blocks at `finalized` commitment guarantees zero reorgs at the ingester cursor.
  * Streaming blocks at `confirmed` commitment yields low latency (~1s), with `chains.confirmations_required` configured to 32 slots (~13s) to transition deposits to `confirmed` in `transactions` only upon full finalization.
  * Reorg handling leverages the existing `idx_transactions_block_hash` and `orphaned` reconciler logic.

### 3. Instruction-Level Transfer Decomposition (`event_index`)
* **Event Indexing:**
  * In Solana, a transaction contains top-level instructions and inner instructions (`meta.innerInstructions` emitted by Cross-Program Invocations / CPIs).
  * `event_index`: Mapped monotonically across the transaction:
    * Top-level instruction index $i$: `event_index = i * 1000`
    * Inner instruction $j$ spawned by instruction $i$: `event_index = i * 1000 + (j + 1)`
  * This guarantees deterministic uniqueness in `UNIQUE (chain_id, tx_hash, event_index)` (T4).

### 4. Transfer Parsing & Address Normalization
* **Native SOL Transfers:**
  * Executed via `SystemProgram.transfer` or `SystemProgram.transferWithSeed` (`11111111111111111111111111111111`).
  * Amount base units: Lamports ($1 \text{ SOL} = 10^9 \text{ lamports}$, `decimals = 9`).
* **SPL Token Transfers:**
  * Executed via Token Program (`TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA`) or Token-2022 (`TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb`):
    * `Transfer` and `TransferChecked` instructions.
  * `asset_id`: Maps to the SPL Token Mint address stored in `assets.contract_or_issuer`.
  * `from_address` / `to_address`: The Token Account addresses (or resolved Owner addresses where custodial tracking monitors the wallet owner).
* **Base58 Normalization (FR-ACC-2):**
  * EVM lowercases addresses (`0x...`); Solana addresses MUST NOT be lowercased.
  * `NormalizeAddress(addr)` for Solana is an identity pass-through, preserving exact Base58 case. The DB trigger `enforce_chain_rules()` already preserves non-EVM address casing.

### 5. SPL Memo Program Mapping onto `memo_type` Vocabulary
* **Memo Program Detection:**
  * SPL Memo Program IDs:
    * Memo v1: `Memo1UhkJRfHyvLMcVucJwxXeuD728EqVDDwQDxFMNo`
    * Memo v2: `MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr`
* **Precedence & Association:**
  * A Solana transaction containing both a transfer and a Memo instruction associates the memo with the transfer events within that transaction.
  * `memo_type`: Set to `'text'` or `'id'` depending on customer attribution format (mirrors Stellar memo handling).
  * `memo`: The UTF-8 string payload extracted from the Memo instruction data.

---

## Effort Estimate & Work Breakdown

| Milestone / Component | Scope | Estimated Effort |
| :--- | :--- | :--- |
| **1. Solana RPC Client & Streamer** | WebSocket `slotSubscribe` / `blockSubscribe` or polling `getBlock(slot)` with `commitment: "finalized"` and skipped-slot fault tolerance. | 3 - 4 engineer-days |
| **2. Instruction Parser (Native + SPL)** | Decode System Program transfers, SPL Token transfers (Token & Token-2022), inner instructions CPI parsing. | 4 - 5 engineer-days |
| **3. Memo Association & Route Resolution** | Extract SPL Memo program instructions, map UTF-8 payloads to `memo_type/memo`, feed into route resolution. | 2 engineer-days |
| **4. Conformance & Smoke Tests** | Record live mainnet/devnet Solana fixtures, multi-transfer test cases, uint64 lamports/decimals, base58 casing checks. | 3 engineer-days |
| **Total Estimate** | Full production adapter implementation | **12 - 14 engineer-days** (~2.5 sprints) |

---

## Decision Outcome
ADR accepted as the formal spike specification for SVM integration in Phase 3. No production code is introduced in this phase.
