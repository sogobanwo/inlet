import type {
  ApiKey,
  Delivery,
  DepositRoute,
  Env,
  Member,
  ProofBatch,
  Transfer,
  Wallet,
  WebhookEndpoint,
} from "./sample-types";

// Deterministic placeholder data until the API is wired. Everything is scoped
// by environment so switching Sandbox/Live visibly re-scopes the dashboard.

const FUNDING_ADDRESS = "GA7QYNF7X9K2M4P8Q1R3S5T7U9V0W2X4Y6Z8A0B2C4D6E8F0P7UJVSGZ";

const hex = (seed: string) => {
  // Stable pseudo-hex derived from the seed; display-only.
  let h = 0;
  for (const c of seed) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  let out = "";
  for (let i = 0; i < 8; i++) {
    h = (h * 1103515245 + 12345) >>> 0;
    out += h.toString(16).padStart(8, "0");
  }
  return out.slice(0, 64);
};

function wallets(env: Env): Wallet[] {
  const p = env === "live" ? "wal_L" : "wal_S";
  return [
    { id: `${p}7Qy8Xk2M4p9Lxm4Rt`, label: "Stellar payouts", createdAt: "2026-05-14", routeCount: 12, status: "active" },
    { id: `${p}3Fb2Rq8Np1Vzc7Kd`, label: "Merchant settlement", createdAt: "2026-05-02", routeCount: 5, status: "active" },
    { id: `${p}9Kc1Tm5Qw3Yxa2Ne`, label: "Remittance inflow", createdAt: "2026-04-19", routeCount: 28, status: "active" },
  ];
}

function routes(env: Env): DepositRoute[] {
  const w = wallets(env);
  const memoBase = env === "live" ? 84210930 : 55102930;
  return [
    { id: "rt_09fa1c", walletId: w[0].id, walletLabel: w[0].label, address: FUNDING_ADDRESS, memo: String(memoBase + 7), memoType: "text", active: true, createdAt: "2026-05-14" },
    { id: "rt_2b8e77", walletId: w[1].id, walletLabel: w[1].label, address: FUNDING_ADDRESS, memo: String(memoBase + 8), memoType: "text", active: true, createdAt: "2026-05-10" },
    { id: "rt_6d310a", walletId: w[2].id, walletLabel: w[2].label, address: FUNDING_ADDRESS, memo: String(memoBase + 12), memoType: "id", active: false, createdAt: "2026-04-28" },
  ];
}

function transfers(env: Env): Transfer[] {
  const w = wallets(env);
  const memoBase = env === "live" ? 84210930 : 55102930;
  const memo = (n: number) => String(memoBase + n);
  const mk = (
    id: string,
    status: Transfer["status"],
    m: string | null,
    amountRaw: string,
    conf: number,
    block: number | null,
    age: string,
    detectedAt: string,
    confirmedAt: string | null,
    walletIdx = 0,
  ): Transfer => ({
    id,
    chain: "stellar",
    txHash: hex(`${env}-${id}`),
    eventIndex: 0,
    outerTxHash: null,
    fromAddress: `GD${id.toUpperCase().slice(4, 8)}USER4K21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9J1L3`,
    toAddress: FUNDING_ADDRESS,
    memoType: m ? "text" : null,
    memo: m,
    amountRaw,
    assetSymbol: "XLM",
    assetDecimals: 7,
    status,
    blockHeight: block,
    blockHash: block ? hex(`${env}-block-${block}`) : null,
    confirmations: conf,
    requiredConfirmations: 31,
    walletId: w[walletIdx].id,
    detectedAt,
    confirmedAt,
    age,
    proof:
      status === "confirmed"
        ? { merkleRoot: hex(`${env}-root-2026-07-19`), pathLength: 3 }
        : null,
  });
  return [
    mk("txn_9f2a41", "confirmed", memo(7), "25000000000", 31, 4192077, "2s", "2026-07-19 14:22:01Z", "2026-07-19 14:22:47Z", 0),
    mk("txn_7b0c88", "pending", memo(8), "4000000000", 12, 4192081, "9s", "2026-07-19 14:21:44Z", null, 1),
    mk("txn_2de510", "confirmed", memo(12), "750000000", 31, 4192074, "31s", "2026-07-19 14:21:12Z", "2026-07-19 14:21:58Z", 2),
    mk("txn_51aa02", "failed", memo(9), "12000000000", 0, 4192069, "1m", "2026-07-19 14:20:31Z", null, 0),
    mk("txn_e94410", "orphaned", null, "500000000", 0, 4191900, "2m", "2026-07-19 14:19:02Z", null, 0),
    mk("txn_3c77aa", "confirmed", memo(3), "9800000000", 31, 4191880, "3m", "2026-07-19 14:18:20Z", "2026-07-19 14:19:04Z", 1),
    mk("txn_8855bc", "confirmed", memo(2), "3255000000", 31, 4191860, "4m", "2026-07-19 14:17:41Z", "2026-07-19 14:18:27Z", 2),
    mk("txn_c210ff", "confirmed", memo(5), "1500000000", 31, 4191811, "6m", "2026-07-19 14:15:10Z", "2026-07-19 14:15:58Z", 0),
    mk("txn_a00c13", "confirmed", memo(4), "60000000000", 31, 4191790, "9m", "2026-07-19 14:12:44Z", "2026-07-19 14:13:29Z", 1),
    mk("txn_57d2e0", "pending", memo(6), "2100000000", 4, 4192088, "11m", "2026-07-19 14:10:03Z", null, 2),
  ];
}

function proofBatches(env: Env): ProofBatch[] {
  const t = transfers(env);
  const s = (x: Transfer) => ({
    txHash: x.txHash,
    memo: x.memo,
    amount: x.amountRaw,
  });
  return [
    { root: hex(`${env}-root-2026-07-19`), transferCount: 128, status: "anchored", createdAt: "2026-07-19", sample: [s(t[0]), s(t[2]), s(t[5])] },
    { root: hex(`${env}-root-2026-07-18`), transferCount: 96, status: "anchored", createdAt: "2026-07-18", sample: [s(t[6]), s(t[7])] },
    { root: hex(`${env}-root-2026-07-17`), transferCount: 141, status: "pending", createdAt: "2026-07-17", sample: [s(t[8])] },
  ];
}

function endpoints(env: Env): WebhookEndpoint[] {
  const host = env === "live" ? "api" : "staging";
  return [
    { id: "we_1a2b3c", url: `https://${host}.acme.com/webhooks/inlet`, status: "active", createdAt: "2026-05-14" },
    { id: "we_4d5e6f", url: `https://${host}2.acme.com/hooks/inlet`, status: "active", createdAt: "2026-05-02" },
    { id: "we_7a8b9c", url: "https://old.acme.com/inlet", status: "disabled", createdAt: "2026-03-11" },
  ];
}

function deliveries(env: Env): Delivery[] {
  const memoBase = env === "live" ? 84210930 : 55102930;
  const memo = (n: number) => String(memoBase + n);
  return [
    {
      id: "dl_01", event: "transfer.confirmed", transferRef: "txn_9f2a41", code: 200, attempts: 1, nextRetry: null,
      payload: { event: "transfer.confirmed", memo: memo(7), amount_raw: "25000000000" },
      signature: "t=1743021600, v1=8c2f4e9a…",
      attemptLog: [{ n: 1, result: "200 · +0s", tone: "ok" }],
    },
    {
      id: "dl_02", event: "transfer.confirmed", transferRef: "txn_7b0c88", code: 500, attempts: 3, nextRetry: "in 2m 14s",
      payload: { event: "transfer.confirmed", memo: memo(8), amount_raw: "4000000000" },
      signature: "t=1743021894, v1=1b6d3f0a…",
      attemptLog: [
        { n: 1, result: "500 · +0s", tone: "err" },
        { n: 2, result: "500 · +30s", tone: "err" },
        { n: 3, result: "retry in 2m 14s", tone: "warn" },
      ],
    },
    {
      id: "dl_03", event: "transfer.pending", transferRef: "txn_2de510", code: 200, attempts: 1, nextRetry: null,
      payload: { event: "transfer.pending", memo: memo(12), amount_raw: "750000000" },
      signature: "t=1743021322, v1=7c4e9b2d…",
      attemptLog: [{ n: 1, result: "200 · +0s", tone: "ok" }],
    },
    {
      id: "dl_04", event: "transfer.failed", transferRef: "txn_51aa02", code: 410, attempts: 5, nextRetry: "stopped",
      payload: { event: "transfer.failed", memo: memo(9), amount_raw: "12000000000" },
      signature: "t=1743020018, v1=5f8a1c6e…",
      attemptLog: [
        { n: 1, result: "410 · +0s", tone: "err" },
        { n: 5, result: "stopped", tone: "err" },
      ],
    },
  ];
}

function apiKeys(env: Env): ApiKey[] {
  const live = env === "live";
  return [
    { id: "key_01", name: "Production server", prefix: live ? "inlet_live_sk_9f2a…" : "inlet_sandbox_sk_9f2a…", createdAt: "2026-05-14", lastUsed: "2s ago" },
    { id: "key_02", name: "CI pipeline", prefix: live ? "inlet_live_sk_7b0c…" : "inlet_sandbox_sk_7b0c…", createdAt: "2026-05-02", lastUsed: "1h ago" },
    { id: "key_03", name: "Old integration", prefix: live ? "inlet_live_sk_2de5…" : "inlet_sandbox_sk_2de5…", createdAt: "2026-01-11", lastUsed: "90d ago" },
  ];
}

export const members: Member[] = [
  { name: "Ava Chen", email: "ava@acme.com", role: "owner" },
  { name: "Ravi Patel", email: "ravi@acme.com", role: "developer" },
  { name: "Mia Torres", email: "mia@acme.com", role: "viewer" },
];

const chartSeries: Record<"7d" | "30d" | "90d", number[]> = {
  "7d": [3200, 4100, 2800, 5200, 4800, 6100, 5400],
  "30d": [3.2, 4.1, 2.8, 5.2, 4.8, 6.1, 5.4, 4.9, 5.5, 6.2, 5.8, 4.4, 6.6, 7.1, 5.9, 6.3, 5.1, 4.7, 6.8, 7.4, 6.2, 5.6, 6.9, 7.2, 6.4, 5.8, 7.1, 6.7, 7.6, 6.9].map((v) => v * 1000),
  "90d": [42, 48, 51, 47, 55, 58, 53, 61, 57, 64, 68, 62].map((v) => v * 1000),
};

export function getChartSeries(env: Env, range: "7d" | "30d" | "90d"): number[] {
  const scale = env === "live" ? 4 : 1;
  return chartSeries[range].map((v) => v * scale);
}

export function getData(env: Env) {
  return {
    wallets: wallets(env),
    routes: routes(env),
    transfers: transfers(env),
    proofBatches: proofBatches(env),
    endpoints: endpoints(env),
    deliveries: deliveries(env),
    apiKeys: apiKeys(env),
  };
}

// Impure factories live here (not in component render scope) so the
// React Compiler purity rule stays satisfied at the call sites.
export const generated = {
  memo(env: Env): string {
    return String((env === "live" ? 84210930 : 55102930) + 40 + Math.floor(Math.random() * 900));
  },
  apiKey(env: Env): string {
    return `inlet_${env}_sk_${hex(`key-${Math.random()}`).slice(0, 32)}`;
  },
  signingSecret(env: Env): string {
    return `whsec_${env}_${hex(`whsec-${Math.random()}`).slice(0, 32)}`;
  },
  route(env: Env, wallet: Wallet): DepositRoute {
    return {
      id: `rt_${hex(`route-${Math.random()}`).slice(0, 6)}`,
      walletId: wallet.id,
      walletLabel: wallet.label,
      address: FUNDING_ADDRESS,
      memo: this.memo(env),
      memoType: "text",
      active: true,
      createdAt: new Date().toISOString().slice(0, 10),
    };
  },
  fundingAddress: FUNDING_ADDRESS,
};
