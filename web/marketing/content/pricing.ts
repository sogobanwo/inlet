export const header = {
  title: "Start free. Pay as deposits scale.",
  lede: "A free sandbox to build against, usage-based pricing when you go live, and custom terms when volume and compliance demand it.",
};

// Prices are launch placeholders; confirm before GA.
export const tiers = [
  {
    name: "Build",
    description: "Full API in a sandbox environment. Detect, attribute, and prove against test chains.",
    price: "$0",
    priceNote: "/ sandbox",
    cta: { label: "Start in sandbox", href: "/company#early-access", primary: false },
    featured: false,
    features: [
      "Sandbox chains and test deposits",
      "All five pipeline stages",
      "Merkle proof export",
      "Community support",
    ],
  },
  {
    name: "Scale",
    description: "Go live with usage-based pricing. Only pay for transfers you actually settle.",
    price: "$0.10",
    priceNote: "/ settled transfer",
    cta: { label: "Get early access", href: "/company#early-access", primary: true },
    featured: true,
    features: [
      "Everything in Build",
      "Mainnet detection and settlement",
      "Signed webhooks with retries",
      "Reconciliation ops queue",
      "Email and chat support",
    ],
  },
  {
    name: "Enterprise",
    description: "Volume pricing, dedicated infrastructure, and compliance support for regulated flows.",
    price: "Custom",
    priceNote: "",
    cta: { label: "Talk to us", href: "/company#early-access", primary: false },
    featured: false,
    features: [
      "Everything in Scale",
      "Volume and committed-use pricing",
      "SSO and audit logging",
      "Dedicated support and SLA",
      "Security review and DPA",
    ],
  },
];

export const faqs = [
  {
    q: "What counts as a settled transfer?",
    a: "A transfer that Inlet has detected, attributed to a route, reconciled, and committed to a Merkle proof. Detected but unsettled transfers, and anything sitting in the ops queue, are never billed.",
  },
  {
    q: "Which chains are supported?",
    a: "Inlet is chain-agnostic by design and launches Stellar-first. The architecture treats chains as pluggable, so additional networks come online without changing your integration.",
  },
  {
    q: "Do I need one address per customer?",
    a: "No. You use one funding address plus deposit routes: platform-assigned memo values that attribute each incoming transfer to the right account. Route resolution handles every memo type and precedence rule for you.",
  },
  {
    q: "Can my finance team verify settlement without us?",
    a: "Yes, that is the point. Every settled transfer exports with a Merkle proof that verifies offline using the open SDK. No access to your systems required.",
  },
  {
    q: "Is there a free trial for Scale?",
    a: "Early-access teams start in the sandbox at no cost and move to usage-based pricing when they go live. Reach out and we will size a plan to your volume.",
  },
];
