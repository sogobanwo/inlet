# ADR 0001: Native ETH Transfer Detection Strategy

## Status
Accepted

## Date
2026-11-20

## Context & Problem Statement
EVM chains (such as Ethereum and Polygon) handle token transfers and native asset transfers (ETH, POL) differently:
- **ERC-20 tokens** emit standardized `Transfer(address indexed from, address indexed to, uint256 value)` event logs. These can be reliably extracted via standard `eth_getLogs` across all JSON-RPC providers with zero dependency on node architecture.
- **Native ETH/POL transfers** do not emit event logs when transferred directly. Monitored custodial and deposit accounts can receive native currency in two ways:
  1. **External (top-level) transactions:** A user's Externally Owned Account (EOA) initiates a standard transfer transaction directly to the monitored address (`to = monitored_account`, `value > 0`).
  2. **Internal transactions (contract calls):** A smart contract executes an internal opcode (`CALL`, `CALLCODE`, `SELFDESTRUCT`) transferring native balance to the monitored address (e.g., DEX swaps with ETH unwraps, multisig wallet payouts, aggregator contract forwards).

We must decide the platform strategy for detecting native ETH/POL deposits to monitored accounts.

## Considered Options
1. **Option 1: External Transactions Only (Chosen for v1)**
   - Scan top-level transactions in mined blocks (`eth_getBlockByNumber(..., fullTransactions=true)`).
   - If `tx.to` matches a monitored account and `tx.value > 0`, emit an ingest transfer.
2. **Option 2: Deep Call Tracing (`trace_block` or `debug_traceBlockByNumber`)**
   - Execute block tracing for every block to inspect internal call frames.
3. **Option 3: Pluggable / Dual Mode**
   - Support top-level transactions by default, with an optional tracer provider when available.

## Decision Drivers
- **Provider Redundancy & Portability:** The platform requires multi-provider failover across commodity RPC endpoints (e.g., Alchemy, Infura, QuickNode, local Geth/Nethermind nodes). Standard JSON-RPC (`eth_getBlockByNumber`) is supported universally by every EVM node and tier. Tracing APIs (`trace_block`, `debug_traceBlock`) are proprietary, disabled on standard tiers, or vary drastically by node client (Geth `debug_` vs OpenEthereum/Nethermind/Erigon `trace_`).
- **Cost and Resource Overhead:** Trace payloads on active chains (Ethereum/Polygon) range from megabytes to tens of megabytes per block. Processing traces increases bandwidth and CPU consumption by 10x–50x and triggers severe RPC rate limiting.
- **Operational Predictability:** Deposit platforms require resilient, low-latency block streaming with predictable failover.

## Decision Outcome
**Adopt Option 1 (External Transactions Only)** as the baseline EVM native transfer detection strategy for v1, with the internal-transfer gap explicitly documented and managed through customer support and deposit routing rules.

### Coverage Trade-offs & Accepted Gap
- **Supported:** All direct EOA-to-account native transfers (e.g. transfers from exchanges, hardware wallets, and personal wallets).
- **Unsupported (Coverage Gap):** Internal native transfers originating from smart contracts (e.g. DEX unwraps, contract proxies, contract-based payout scripts).
- **Alternative for Customers:** Customers routing funds from smart contracts must use wrapped native tokens (e.g., WETH, WPOL) or ERC-20 assets (USDC, USDT), or deposit via EOAs.

## Support & Operational Guidance
1. **Customer Communication & Terms:**
   - Platform UI and API documentation must instruct users: *"Send native ETH/POL directly from an external wallet (EOA). Do not send native currency directly from smart contracts or internal contract transactions. For smart contracts, use ERC-20 or WETH."*
2. **Missing Deposit Inquiries:**
   - When a customer reports a missing native deposit:
     1. Search for the transaction hash on an EVM explorer (e.g. Etherscan).
     2. If the `To` field shows a contract address and the deposit was an "Internal Txns" transfer, inform the customer that contract-initiated internal transfers are not supported by the standard EOA ingestion pipeline.
     3. Ops can manually inspect and credit the funds via the manual reconciliation workflow if confirmed on-chain.
