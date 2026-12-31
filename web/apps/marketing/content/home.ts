export const hero = {
  eyebrow: "Live on Stellar testnet",
  lede: "Inlet detects crypto deposits for exchanges, wallets and payment companies, credits each one to the right customer, and publishes proof of both to a smart contract. Customers get a receipt they can check themselves, with no account.",
};

// A real testnet deposit from the live demo account.
export const demoDeposit = {
  tx: "bc0d039a9908d7b335163fc1717001e231a367f0b73edacb0b84d9cfe7dff44c",
  anchorTx: "035ca31fdb13ef3c7c58f2762456ca2d2ab37d5ba9ab0c8e656e29d419d08bb9",
  receipt: "/receipt#eyJ0cmFuc2ZlciI6eyJhbW91bnRfcmF3IjoiMjUwMDAwMDAwIiwiYXNzZXRfaWQiOiIxZjVjZTA4MS1lNmI3LTRkZmQtYjUzMy1jZDRiZGJjYjRiNWMiLCJjaGFpbiI6InN0ZWxsYXIiLCJldmVudF9pbmRleCI6MCwiZnJvbV9hZGRyZXNzIjoiR0I2U1FIMlNUM1RFNElWN0hXVkJSNlM3R0k1S1ZLSDdITlVQRUczWEtUSVpNQ1BXV1dWQVFaS1QiLCJ0b19hZGRyZXNzIjoiR0RKRFZYRlBTR081VUFIWU9DVFRZR0U2V1JWSkVRWFVOTU1VMlNaRUlVWE5NVkVJV0k2QTRFUlciLCJ0eF9oYXNoIjoiYmMwZDAzOWE5OTA4ZDdiMzM1MTYzZmMxNzE3MDAxZTIzMWEzNjdmMGI3M2VkYWNiMGI4NGQ5Y2ZlN2RmZjQ0YyJ9LCJwcm9vZiI6eyJhbmNob3JDb250cmFjdCI6IkNDT1BDWUVXUkM1SFNTNUU1TE1CS1YyV1AyNktDTDdGRlhMQVFVQ1VJU09BUlFDRERKNUtQRURBIiwibWVya2xlUm9vdCI6Ijk4OGNiNTlkMTc1MDRkOWExYmMyYWFjOTkxMzYyZDc3ODhhYTU1Y2U4YTdmNWQxOWM3MjRjNGRiMTNiMjhlOGMiLCJwcm9vZlBhdGgiOlt7Imhhc2giOiJlZTNiOWJjYzRlZjNlOTE5MTg5NWRiNzgyZWJlZGY5MzcxOGQ0N2UzMmRhN2YxNzI2MmMwYWI2NWEwZTIwYmE2IiwicG9zaXRpb24iOiJsZWZ0In1dLCJjdXN0b21lcklkIjoiMGNkZmM2ZWEtYzY0Zi00OGJhLThjYjUtZTgwZWZjNWY0YzE5Iiwic2FsdCI6IjgzOGU5NDhmYmVjZjE1NWM5MWYyYTg4NjI5MjY5OGU4In19",
};

export const pipelineStages = [
  { n: "1", delay: "0s", label: "Detected on Stellar", value: "tx bc0d039a…f44c · ledger 6,537,032" },
  { n: "2", delay: "2s", label: "Customer found", value: "memo 1001 → Bob" },
  { n: "3", delay: "4s", label: "Credited", value: "25.0000000 XLM" },
  { n: "4", delay: "6s", label: "Proof published", value: "root 988cb59d…8e8c ✓ on-chain" },
];

export const proofStrip = {
  text: "Every credited deposit gets a proof, published to a Soroban contract.",
  root: "988cb59d…8e8c",
  href: `https://stellar.expert/explorer/testnet/tx/${demoDeposit.anchorTx}`,
};

export const pillars = [
  {
    icon: "◉",
    eyebrow: "Detect",
    title: "Real-time deposit detection",
    body: "Inlet watches the chain and detects incoming payments per block, atomically. A block is fully processed or not at all. No half-states, no double counting.",
  },
  {
    icon: "⟿",
    eyebrow: "Attribute",
    title: "Memo-based routing",
    body: "One funding address plus deposit routes. The memo on each payment says who it belongs to. A missing or wrong memo is held for review, never dropped or guessed.",
  },
  {
    icon: "◆",
    eyebrow: "Prove",
    title: "Receipts customers can check",
    body: "Each deposit, and the customer it was credited to, is published to a Soroban contract as part of a batch. Customers open a receipt link and check it against Stellar, without going through Inlet.",
  },
];

export const howItWorks = {
  eyebrow: "How it works",
  title: "Five stages, one verifiable record",
  lede: "Every deposit moves through the same deterministic pipeline. No half-states and no silent balance drift: a block is processed atomically or not at all.",
  steps: [
    { n: "1", title: "Detect", body: "Atomic per-block ingestion spots the incoming transfer.", artifact: "ledger 6,537,032" },
    { n: "2", title: "Attribute", body: "Route resolution maps the memo to a customer account.", artifact: "memo 1001" },
    { n: "3", title: "Reconcile", body: "A state machine confirms; mismatches go to the ops queue.", artifact: "status: confirmed" },
    { n: "4", title: "Prove", body: "The batch fingerprint is published to a Soroban contract.", artifact: "root 988cb59d…8e8c" },
    { n: "5", title: "Notify", body: "A signed, replay-protected webhook fires with retry.", artifact: "x-inlet-signature" },
  ],
};

export const codeSection = {
  eyebrow: "Developer-first",
  title: "Integrate in an afternoon",
  lede: "A zero-dependency TypeScript SDK that treats amounts as exact base units, verifies signed webhooks, and checks Merkle proofs offline. One funding address, memo-based routing, no per-user address sprawl.",
  points: [
    "Zero runtime dependencies, audit the whole surface",
    "Base-unit amounts with BigInt helpers, never floats",
    "Offline signature and proof verification",
  ],
};

export const stats = [
  { value: "testnet", label: "XLM, USDC and EURC; not audited, so no real funds yet" },
  { value: "atomic", label: "per-block ingestion, no half-states" },
  { value: "≥1", label: "at-least-once signed webhook delivery" },
  { value: "0", label: "runtime dependencies in the SDK" },
];

export const opsTeaser = {
  eyebrow: "Operational depth",
  title: "Discrepancies queue. Balances don't drift.",
  body: "Every detected transfer runs through a reconciliation state machine. Anything that does not cleanly resolve lands in an ops queue for a human review. It never silently corrupts a balance. The entries here are examples.",
  link: { label: "See the reconciliation model →", href: "/product#reconcile" },
  queue: [
    { tone: "warn", id: "txn_9f2a41", reason: "amount below expected route minimum", amount: "12.5000000" },
    { tone: "err", id: "txn_7b0c88", reason: "unknown memo, no matching route", amount: "400.0000000" },
    { tone: "warn", id: "txn_2de510", reason: "duplicate hash within block window", amount: "75.0000000" },
  ] as const,
};

export const receiptSection = {
  eyebrow: "Try it now",
  title: "This is a real receipt. Check it.",
  body: "Bob is a made-up customer, but the payment is real: 25 XLM on Stellar testnet. Open his receipt and your browser asks the contract directly whether Inlet credited it to him. In the demo you can also try a false amount or another customer, and the contract says no.",
  receiptLabel: "Open Bob's receipt",
  txLabel: "See the payment on Stellar",
  txHref: `https://stellar.expert/explorer/testnet/tx/${demoDeposit.tx}`,
};

export const finalCta = {
  title: "Don't trust your ledger. Verify it.",
  lede: "Open the read-only demo to see real testnet deposits, and check their proofs on Stellar yourself. No account needed.",
};
