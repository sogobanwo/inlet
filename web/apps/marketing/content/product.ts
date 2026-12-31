import type { KvRow } from "@/components/ui/primitives";

export const header = {
  eyebrow: "Product · how it works",
  title: "From incoming transfer to a verifiable record",
  lede: "Every deposit moves through the same five-stage pipeline: detect, attribute, reconcile, prove, notify. It is deterministic and atomic. A block is processed in full or not at all, so balances never silently drift.",
};

export interface Stage {
  id: string;
  n: string;
  title: string;
  body: string;
  artifact: { title: string; rows: KvRow[] };
}

export const stages: Stage[] = [
  {
    id: "detect",
    n: "01",
    title: "Detect",
    body: "Inlet watches the chain and ingests each block atomically. Incoming transfers are detected in real time with no half-states and no double counting. If a block cannot be fully processed, none of it is. XLM and Circle's USDC and EURC work from the start. Any other token waits for approval, so a fake USDC is never announced as a payment.",
    artifact: {
      title: "detected transfer",
      rows: [
        { k: "chain", v: "stellar", tone: "primary" },
        { k: "block", v: "4,192,077" },
        { k: "tx", v: "8c2f4e9a…41c7" },
        { k: "amount_raw", v: "25000000000", tone: "accent" },
        { k: "status", v: "pending", tone: "ok" },
      ],
    },
  },
  {
    id: "attribute",
    n: "02",
    title: "Attribute",
    body: "One funding address, many customers. A deposit route maps a platform-assigned memo to an account. Route resolution handles every memo type and precedence rule exhaustively, so each transfer is attributed to exactly one account.",
    artifact: {
      title: "resolved route",
      rows: [
        { k: "memo", v: '"84210937"', tone: "accent" },
        { k: "match", v: "exact", tone: "ok" },
        { k: "route", v: "rt_09fa…" },
        { k: "account", v: "acct_stella_09" },
        { k: "precedence", v: "1 of 1" },
      ],
    },
  },
  {
    id: "reconcile",
    n: "03",
    title: "Reconcile",
    body: "Every detected transfer runs through a reconciliation state machine. Clean matches settle automatically; anything ambiguous lands in an ops queue for a human instead of corrupting a balance.",
    artifact: {
      title: "reconciliation entry",
      rows: [
        { k: "detected", v: "2500.0000000" },
        { k: "expected", v: "2500.0000000" },
        { k: "delta", v: "0.0000000", tone: "ok" },
        { k: "transition", v: "pending → confirmed", tone: "primary" },
      ],
    },
  },
  {
    id: "prove",
    n: "04",
    title: "Prove",
    body: "Each settled transfer, and the customer it was credited to, is committed to a Merkle tree whose root is published to a Soroban contract. The customer gets a receipt link and checks it against Stellar, with no account. Teams can also verify offline with the open SDK.",
    artifact: {
      title: "merkle proof",
      rows: [
        { k: "leaf", v: "h(txn_9f2a41)" },
        { k: "path", v: "3 siblings" },
        { k: "root", v: "9f2a…7c1d", tone: "primary" },
        { k: "verify", v: "true", tone: "ok" },
      ],
    },
  },
  {
    id: "notify",
    n: "05",
    title: "Notify",
    body: "A signed, timestamped webhook fires with at-least-once delivery and retry with backoff. The HMAC-SHA256 signature is replay-protected and verified by the SDK in one call.",
    artifact: {
      title: "signed webhook",
      rows: [
        { k: "event_type", v: "tx.confirmed", tone: "primary" },
        { k: "x-inlet-signature", v: "t=1743…, v1=8c2f…" },
        { k: "delivery", v: "at-least-once" },
        { k: "retry", v: "exp backoff" },
      ],
    },
  },
];
