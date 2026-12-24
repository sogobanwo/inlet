import type {
  AuditEntry,
  CrossTransfer,
  DeliveryStreamRow,
  FailingEndpoint,
  Operator,
  RecentBlock,
  ReconItem,
  Tenant,
} from "./types";

// Deterministic placeholder data for the staff console. Display-only.

export const currentOperator: Operator = {
  name: "Ravi Okonkwo",
  handle: "ravi.okonkwo",
  email: "ravi.okonkwo@inlet.dev",
  role: "analyst",
};

export const operators: Operator[] = [
  currentOperator,
  { name: "Mia Torres", handle: "mia.torres", email: "mia.torres@inlet.dev", role: "support" },
  { name: "Sam Ade", handle: "sam.ade", email: "sam.ade@inlet.dev", role: "platform" },
  { name: "Dana Cole", handle: "dana.cole", email: "dana.cole@inlet.dev", role: "admin" },
];

export const overviewStats = [
  { label: "Open recon items", value: "7", sub: "2 critical · 3 high", tone: "text-err" },
  { label: "Oldest unresolved", value: "42m", sub: "txn_51aa02 · below-min", tone: "text-warn" },
  { label: "Ingestion lag", value: "8s", sub: "stellar · head 4,192,081", tone: "text-ok" },
  { label: "Webhook success", value: "99.4%", sub: "all tenants · 24h", tone: "text-ok" },
  { label: "Throughput", value: "214/m", sub: "transfers detected", tone: "text-ink" },
];

export const healthCards = [
  { title: "Ingestion lag", status: "ok", value: "8s", seed: 1, highlight: "accent" as const },
  { title: "Queue depth", status: "degraded", value: "7", seed: 3, highlight: "warn" as const },
  { title: "Delivery success", status: "ok", value: "99.4%", seed: 5, highlight: "accent" as const },
];

/** Deterministic sparkline series (no Math.random in render path). */
export function sparkSeries(seed: number): number[] {
  return Array.from({ length: 14 }, (_, i) => {
    const v = 40 + Math.round(38 * Math.sin(i * 0.9 + seed) + 18 * Math.cos(i * 0.5 + seed));
    return Math.max(10, Math.min(100, v));
  });
}

export const liveQueue = [
  { id: "lq1", severity: "critical" as const, reason: "Unknown memo, no matching route", tenant: "Acme Payments", tx: "GB1F0C…88QK", age: "2s" },
  { id: "lq2", severity: "high" as const, reason: "Amount below route minimum", tenant: "Northwind PSP", tx: "GC2DE5…10PP", age: "40s" },
  { id: "lq3", severity: "medium" as const, reason: "Duplicate hash in block window", tenant: "Meridian Pay", tx: "GD5AA0…2XZ1", age: "1m" },
  { id: "lq4", severity: "low" as const, reason: "Orphaned after reorg", tenant: "Acme Payments", tx: "GE9B7C…4410", age: "3m" },
];

export const reconItems: ReconItem[] = [
  {
    id: "txn_b1f0c8", severity: "critical", reason: "Unknown memo, no matching route",
    tenant: "Acme Payments", tenantId: "ten_acme_09fa", txHash: "GB1F0C8802D5F8A1C6E0D3B6A9C2F5D8E1B4A7C0F3D6E9B41C788QK",
    fromAddress: "GAX9PP4K21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9J0M2C", memo: "INV-9999",
    amountRaw: "4000000000", blockHeight: 4192081, detectedAt: "2026-07-21 09:14:02Z", age: "2m", assignee: null,
    candidates: [
      { memo: "INV-2041", account: "acct_stella_09", editDistance: 2 },
      { memo: "INV-1999", account: "acct_stella_02", editDistance: 3 },
    ],
  },
  {
    id: "txn_e9b7c4", severity: "critical", reason: "Orphaned after reorg",
    tenant: "Meridian Pay", tenantId: "ten_merd_2de5", txHash: "GE9B7C4410D3B6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F0A44 10",
    fromAddress: "GE10ZZ22XYK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9", memo: "—",
    amountRaw: "500000000", blockHeight: 4191900, detectedAt: "2026-07-21 09:06:31Z", age: "8m", assignee: null,
    candidates: [],
  },
  {
    id: "txn_c2de51", severity: "high", reason: "Amount below route minimum",
    tenant: "Northwind PSP", tenantId: "ten_nwnd_7b0c", txHash: "GC2DE510PPB6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F0A710PP",
    fromAddress: "GCLM4477AAK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9", memo: "5510293847",
    amountRaw: "125000000", blockHeight: 4192074, detectedAt: "2026-07-21 08:59:12Z", age: "15m", assignee: "Ravi O.",
    candidates: [{ memo: "5510293847", account: "acct_north_04", editDistance: 0 }],
  },
  {
    id: "txn_d5aa02", severity: "high", reason: "Duplicate hash in block window",
    tenant: "Acme Payments", tenantId: "ten_acme_09fa", txHash: "GD5AA02XZ1B6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F0A2XZ1",
    fromAddress: "GDBB129F0CK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9", memo: "INV-2039",
    amountRaw: "750000000", blockHeight: 4192069, detectedAt: "2026-07-21 08:52:31Z", age: "22m", assignee: "Mia T.",
    candidates: [{ memo: "INV-2039", account: "acct_stella_11", editDistance: 0 }],
  },
  {
    id: "txn_f3c107", severity: "medium", reason: "Memo matched inactive route",
    tenant: "Volt Remit", tenantId: "ten_volt_51aa", txHash: "GF3C1077AAB6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F0A77AA",
    fromAddress: "GF77AA3C10K21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9", memo: "INV-2037",
    amountRaw: "9800000000", blockHeight: 4191880, detectedAt: "2026-07-21 08:43:20Z", age: "31m", assignee: null,
    candidates: [{ memo: "INV-2037", account: "acct_volt_01", editDistance: 0 }],
  },
  {
    id: "txn_g88015", severity: "low", reason: "Below-minimum dust",
    tenant: "Northwind PSP", tenantId: "ten_nwnd_7b0c", txHash: "GG880155BCB6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F0A55BC",
    fromAddress: "GG550188BCK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9", memo: "5510293812",
    amountRaw: "5000000", blockHeight: 4191860, detectedAt: "2026-07-21 08:32:41Z", age: "42m", assignee: "Ravi O.",
    candidates: [],
  },
];

export const tenants: Tenant[] = [
  { id: "ten_acme_09fa", name: "Acme Payments", plan: "Scale", status: "active", volume30d: "2.4M", openRecon: 3, createdAt: "2026-01-14", wallets: 4, routes: 37, endpoints: 2 },
  { id: "ten_nwnd_7b0c", name: "Northwind PSP", plan: "Scale", status: "active", volume30d: "980.2k", openRecon: 2, createdAt: "2026-02-02", wallets: 3, routes: 21, endpoints: 1 },
  { id: "ten_merd_2de5", name: "Meridian Pay", plan: "Enterprise", status: "active", volume30d: "5.1M", openRecon: 1, createdAt: "2025-11-19", wallets: 9, routes: 64, endpoints: 3 },
  { id: "ten_volt_51aa", name: "Volt Remit", plan: "Build", status: "suspended", volume30d: "0", openRecon: 1, createdAt: "2026-03-28", wallets: 1, routes: 4, endpoints: 1 },
];

export const crossTransfers: CrossTransfer[] = [
  { id: "t1", status: "confirmed", tenant: "Acme Payments", txHash: "GA7QYNF7X9K2M4P8Q1R3S5T7U9V0W2X4Y6Z8A0B2C4D6E8F0P7UJVSGZ", memo: "INV-2041", fromAddress: "GDUSER4K21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G9J0", amountRaw: "25000000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4192077, detectedAt: "2026-07-21 09:12:01Z", age: "2s", reconTouched: false },
  { id: "t2", status: "pending", tenant: "Northwind PSP", txHash: "GB1F0C8802D5F8A1C6E0D3B6A9C2F5D8E1B4A7C0F3D6E9B41C788QK00", memo: "5510293847", fromAddress: "GAX9PP0M2CK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G", amountRaw: "4000000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4192081, detectedAt: "2026-07-21 09:11:44Z", age: "9s", reconTouched: false },
  { id: "t3", status: "confirmed", tenant: "Meridian Pay", txHash: "GC2DE510PPB6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F010PP", memo: "acct_09fa", fromAddress: "GCLM4477AAK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G", amountRaw: "750000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4192074, detectedAt: "2026-07-21 09:11:12Z", age: "31s", reconTouched: true },
  { id: "t4", status: "failed", tenant: "Acme Payments", txHash: "GD5AA02XZ1B6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F02XZ1", memo: "INV-2039", fromAddress: "GDBB129F0CK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G", amountRaw: "1200000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4192069, detectedAt: "2026-07-21 09:10:31Z", age: "1m", reconTouched: false },
  { id: "t5", status: "orphaned", tenant: "Meridian Pay", txHash: "GE9B7C4410D3B6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F04410", memo: null, fromAddress: "GE10ZZ22XYK21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G", amountRaw: "500000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4191900, detectedAt: "2026-07-21 09:09:02Z", age: "2m", reconTouched: true },
  { id: "t6", status: "confirmed", tenant: "Volt Remit", txHash: "GF3C1077AAB6A9C2F5D8E1B4A7C0F3D6E9B41C78C2F4E9A1B6D3F077AA", memo: "INV-2037", fromAddress: "GF77AA3C10K21QXW9RBT3M5P7V0Z2C4E6G8J0L1N3R5T7W9Y1A3C5E7G", amountRaw: "9800000000", assetSymbol: "XLM", assetDecimals: 7, blockHeight: 4191880, detectedAt: "2026-07-21 09:08:20Z", age: "3m", reconTouched: false },
];

export const recentBlocks: RecentBlock[] = [
  { height: 4192081, status: "ok", transfers: 12, ingestedAgo: "8s ago", durationMs: 420 },
  { height: 4192080, status: "ok", transfers: 7, ingestedAgo: "14s ago", durationMs: 380 },
  { height: 4192079, status: "retrying", transfers: null, ingestedAgo: null, durationMs: null },
  { height: 4192078, status: "ok", transfers: 21, ingestedAgo: "26s ago", durationMs: 510 },
];

/** Ingestion-lag series; final bars breach the threshold (amber). */
export const ingestionLagSeries: number[] = [
  69, 70, 64, 51, 34, 16, 6, 6, 6, 6, 11, 27, 42, 53, 57, 55, 47, 36, 25, 18,
  17, 23, 35, 49, 63, 73, 77, 73, 61, 44, 26, 9, 6, 6, 6, 36, 50, 63, 73, 77,
];
export const ingestionLagThreshold = 72;

/** Delivery-success series; a late bar breaches, then recovers (camel). */
export const deliverySuccessSeries: number[] = [
  6, 6, 6, 13, 30, 48, 65, 76, 79, 75, 63, 48, 33, 21, 14, 15, 22, 32, 43, 51,
  54, 50, 40, 25, 10, 6, 6, 6, 6, 20, 38, 55, 68, 74, 72, 89, 76, 62, 51, 46,
];
export const deliverySuccessThreshold = 88;

export const webhookStats = [
  { label: "Success rate", value: "99.4%", sub: "all tenants · 24h", tone: "text-ok" },
  { label: "Backlog depth", value: "140", sub: "undelivered events", tone: "text-warn" },
  { label: "Failing endpoints", value: "2", sub: "across 2 tenants", tone: "text-err" },
  { label: "Delivered / min", value: "198", sub: "rolling 5m", tone: "text-ink" },
];

export const chainStats = [
  { label: "Chain head", value: "4,192,081", sub: "network tip", tone: "text-ink" },
  { label: "Last ingested", value: "4,192,080", sub: "lag 1 block · 8s", tone: "text-ok" },
  { label: "Blocks / min", value: "11.4", sub: "rolling 5m", tone: "text-ink" },
  { label: "Atomic ingestion", value: "holding", sub: "0 half-states", tone: "text-ok" },
];

export const failingEndpoints: FailingEndpoint[] = [
  { url: "https://old.acme.com/inlet", tenant: "Acme Payments", status: "failing", success24h: "41.2%", backlog: 128, tenantSide: true },
  { url: "https://api.volt.io/hooks", tenant: "Volt Remit", status: "retrying", success24h: "88.0%", backlog: 12, tenantSide: true },
  { url: "https://api.acme.com/webhooks/inlet", tenant: "Acme Payments", status: "healthy", success24h: "99.9%", backlog: 0, tenantSide: false },
  { url: "https://hooks.meridian.co/inlet", tenant: "Meridian Pay", status: "healthy", success24h: "100%", backlog: 0, tenantSide: false },
];

export const deliveryStream: DeliveryStreamRow[] = [
  { event: "transfer.confirmed", tenant: "Acme Payments", code: 500, attempt: 3, age: "2s" },
  { event: "transfer.confirmed", tenant: "Meridian Pay", code: 200, attempt: 1, age: "4s" },
  { event: "transfer.failed", tenant: "Volt Remit", code: 503, attempt: 2, age: "9s" },
  { event: "transfer.pending", tenant: "Acme Payments", code: 200, attempt: 1, age: "12s" },
];

export const auditEntries: AuditEntry[] = [
  {
    id: "a1", when: "2026-07-21 09:14:32Z", operator: "ravi.okonkwo", action: "recon.assign",
    tenant: "Acme Payments", resource: "txn GB1F0C…88QK",
    before: "status: queued\nreason: unknown_memo\naccount: null",
    after: "status: settled\nreason: manual_assign\naccount: acct_stella_09",
    note: "Customer confirmed memo typo via ticket #4821. Assigned to the intended account.",
  },
  {
    id: "a2", when: "2026-07-21 09:12:05Z", operator: "mia.torres", action: "tenant.view",
    tenant: "Meridian Pay", resource: "ten_merd_2de5",
    before: "scope: none", after: "scope: ten_merd_2de5",
    note: "Investigating support ticket #4830 on a missing settlement.",
  },
  {
    id: "a3", when: "2026-07-21 08:58:41Z", operator: "sam.ade", action: "recon.ignore",
    tenant: "Northwind PSP", resource: "txn GG8801…55BC",
    before: "status: queued\nreason: below_minimum", after: "status: ignored\nreason: dust",
    note: "Below-minimum dust, no attribution expected.",
  },
  {
    id: "a4", when: "2026-07-21 08:40:19Z", operator: "ravi.okonkwo", action: "tenant.suspend",
    tenant: "Volt Remit", resource: "ten_volt_51aa",
    before: "status: active", after: "status: suspended",
    note: "Compliance hold pending KYB review.",
  },
  {
    id: "a5", when: "2026-07-21 08:31:02Z", operator: "mia.torres", action: "transfer.lookup",
    tenant: "Acme Payments", resource: "txn GA7QYN…VSGZ",
    before: "scope: none", after: "scope: cross-tenant read",
    note: "Confirmed settlement for ticket #4812.",
  },
];
