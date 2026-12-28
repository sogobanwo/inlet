# ADR 0007: Stellar Muxed (MED25519) Address Multiplexing Option

## Status
Accepted

## Date
2026-11-21

## Context & Problem Statement
Stellar accounts commonly utilize transaction memos (`memo_type = 'id'`) to multiplex customer deposits onto a shared custodial account (PRD §4.3, FR-RTE-4). While effective, memo routing introduces a UX liability: customers or third-party exchanges frequently forget to include the memo or format it incorrectly, stranding deposits in the unrouted reconciliation queue.

CAP-0027 and SEP-0023 introduced **Muxed Accounts** (starting with `M...` instead of `G...`), encoding a base 32-byte Ed25519 public key combined with a 64-bit unsigned routing integer identifier (`id`) into a single 69-character Base32 StrKey.

We must resolve Issue #40 (PRD P2-2):
1. **Architecture Decision:** Demux $M \to (G, id)$ at ingestion vs. watch $M$-addresses directly in `monitored_accounts`.
2. **Deposit UX Comparison:** Compare M-address multiplexing against memo routing.
3. **Implementation Plan:** Support per-account configuration and adapter parsing.

---

## Architectural Decision: Demux-vs-Direct Evaluation

### Option 1: Watch $M$-Addresses Directly in `monitored_accounts`
* Every customer deposit route creates a separate `monitored_accounts` row with `address = 'M...'`.
* **Drawbacks:**
  * Fundamentally violates physical/logical separation: `monitored_accounts` is intended to reflect physical on-chain custodial accounts (the private key identity held in custody).
  * High operational bloat: 100,000 customers would create 100,000 `monitored_accounts` rows, defeating shared custodial monitoring.
  * Stellar Horizon streams transactions by the underlying `G...` account. Filtering streams by individual virtual $M$-addresses is unsupported or requires querying Horizon repeatedly per virtual account.

### Option 2: Demux $M \to (G, id)$ at Adapter Boundary (Chosen Option)
* **Design:**
  * Custody monitors the physical base account `G...` in `monitored_accounts`.
  * The Stellar adapter normalizes and demuxes incoming destination addresses:
    * If `op.To` is a standard `G...` address, it passes through as `To = G...`, and transaction memos are preserved.
    * If `op.To` is a muxed `M...` address, the adapter parses `M...` via SEP-0023 into `(G..., id)`.
    * It sets `Transfer.To = G...` and, if no transaction memo was provided, injects `MemoType = 'id'` and `Memo = strconv.FormatUint(id, 10)`.
* **Advantages:**
  * **Minimal Schema Changes:** `transactions.muxed_id` (migration 21) keeps the M-address ID so staff can see both sides of a conflict. Routing uses existing `deposit_routes` routing tables (`monitored_account_id = G-account, memo_type = 'id', memo = '<id>'`).
  * **Unified Ingestion & Settlement:** Route resolution, Merkle batching, leaf hashing, and confirmation poller logic function identically for both memo and muxed deposits.
  * **Safe Fallback:** If a transaction includes BOTH an M-address and a transaction memo:
    * If the memo is an `id` memo with the same value, the deposit routes normally.
    * Any other memo is a conflict: neither wins, and the transfer goes to the reconciliation queue for ops review.

---

## Deposit UX Comparison: Muxed Addresses vs. Memos

| Dimension | Standard Memo Routing (`G...` + Memo ID) | Muxed Address Routing (`M...`) |
| :--- | :--- | :--- |
| **User Input Fields** | **Two separate fields:** Address (`G...`) AND Memo (`1001`). | **Single field:** M-address (`MA...`). |
| **Error / Drop Rate** | **High:** Users frequently omit memos; exchanges may omit memo fields on withdrawal. | **Near Zero:** The routing tag is embedded in the address itself. |
| **Exchange Support** | Supported universally by all centralized exchanges and wallets. | Supported by modern Stellar wallets (Freighter, Albedo, Lobstr) and major exchanges, but legacy senders may reject `M...` as invalid. |
| **Customer Guidance** | *"Send funds to G..., and you MUST include memo 1001 or funds will be lost."* | *"Send funds to MA... (If your wallet doesn't support M-addresses, send to G... with memo 1001)."* |

---

## Implementation & Conformance

The Stellar adapter implementation supports demuxing via `DecodeMuxedAddress`:
```go
// DecodeMuxedAddress splits a Stellar M-address into its base G-address and uint64 ID.
// If addr is already a standard G-address, it returns (addr, nil, nil).
func DecodeMuxedAddress(addr string) (baseG string, id *uint64, err error)
```
During operation parsing:
1. `op.To` is checked with `strkey.DecodeMuxedAccount(addr)`.
2. If `addr` is an `M...` address:
   * `transfer.To` is set to the base `G...` address.
   * `transfer.MuxedID` is set to the ID.
   * If `transfer.Memo` is unset, `transfer.MemoType = "id"` and `transfer.Memo = idStr`.
   * Otherwise the memo is kept, and `Transfer.ConflictingCustomer` decides whether the two agree. Both the ingester and the deposit finder check it before resolving a route.
3. Conformance unit tests verify decoding and parsing of muxed transactions into canonical routed transfers.
