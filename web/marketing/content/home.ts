export const hero = {
  eyebrow: "Chain-agnostic · Stellar first",
  lede: "Inlet is wallet infrastructure for businesses that move money on-chain. Detect incoming deposits in real time, attribute every transfer to the right account, and settle with cryptographic proofs your customers can verify themselves.",
};

export const pipelineStages = [
  { n: "1", delay: "0s", label: "Detected on-chain", value: "tx 8c2f4e9a…41c7 · block 4,192,077" },
  { n: "2", delay: "2s", label: "Route resolved", value: "memo '84210937' → acct_stella_09" },
  { n: "3", delay: "4s", label: "Attributed", value: "2500.0000000 XLM" },
  { n: "4", delay: "6s", label: "Proof issued", value: "root 9f2a…7c1d ✓ verifiable" },
];

export const proofStrip = {
  text: "Every settled transfer ships with a verifiable Merkle proof.",
  root: "9f2a…7c1d",
};

// Placeholder segments until real customer logos exist.
export const marqueeItems = [
  "Exchanges",
  "Fintechs",
  "PSPs",
  "Remittance",
  "Neobanks",
  "Marketplaces",
];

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
    body: "One funding address plus deposit routes. Memo values attribute each transfer to the right account automatically, with every memo type and precedence rule handled exhaustively.",
  },
  {
    icon: "◆",
    eyebrow: "Prove",
    title: "Merkle settlement proofs",
    body: "Every settled transfer exports with a cryptographic Merkle proof, independently verifiable with the open SDK. Don't trust your ledger. Verify it.",
  },
];

export const howItWorks = {
  eyebrow: "How it works",
  title: "Five stages, one verifiable record",
  lede: "Every deposit moves through the same deterministic pipeline. No half-states and no silent balance drift: a block is processed atomically or not at all.",
  steps: [
    { n: "1", title: "Detect", body: "Atomic per-block ingestion spots the incoming transfer.", artifact: "block 4,192,077" },
    { n: "2", title: "Attribute", body: "Route resolution maps the memo to a customer account.", artifact: "memo '84210937'" },
    { n: "3", title: "Reconcile", body: "A state machine confirms; mismatches go to the ops queue.", artifact: "status: confirmed" },
    { n: "4", title: "Prove", body: "A Merkle proof is generated for the settled transfer.", artifact: "root 9f2a…7c1d" },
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
  { value: "36", label: "schema invariants enforced in CI" },
  { value: "atomic", label: "per-block ingestion, no half-states" },
  { value: "≥1", label: "at-least-once signed webhook delivery" },
  { value: "0", label: "runtime dependencies in the SDK" },
];

export const opsTeaser = {
  eyebrow: "Operational depth",
  title: "Discrepancies queue. Balances don't drift.",
  body: "Every detected transfer runs through a reconciliation state machine. Anything that does not cleanly resolve lands in an ops queue for a human review. It never silently corrupts a balance. This is a glimpse; the full console is where your team lives.",
  link: { label: "See the reconciliation model →", href: "/product#reconcile" },
  queue: [
    { tone: "warn", id: "txn_9f2a41", reason: "amount below expected route minimum", amount: "12.5000000" },
    { tone: "err", id: "txn_7b0c88", reason: "unknown memo, no matching route", amount: "400.0000000" },
    { tone: "warn", id: "txn_2de510", reason: "duplicate hash within block window", amount: "75.0000000" },
  ] as const,
};

// Placeholder until a real case study lands.
export const testimonial = {
  quote:
    "We stopped reconciling deposits by hand the week we integrated. The Merkle proofs mean our finance team verifies settlement without ever asking us to.",
  attribution: "Design partner",
  detail: "placeholder case study",
};

export const finalCta = {
  title: "Don't trust your ledger. Verify it.",
  lede: "Start in a free sandbox, detect your first deposit today, and export a proof anyone can check.",
};
