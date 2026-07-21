// Staff-console domain types. Mirrors backend vocabulary; display-shaped.

export type Severity = "critical" | "high" | "medium" | "low";
export type Role = "analyst" | "support" | "platform" | "admin";
export type TransferStatus = "confirmed" | "pending" | "failed" | "orphaned";

export interface Operator {
  name: string;
  handle: string;
  email: string;
  role: Role;
}

export interface ReconItem {
  id: string;
  severity: Severity;
  reason: string;
  tenant: string;
  tenantId: string;
  txHash: string;
  fromAddress: string;
  memo: string;
  amountRaw: string;
  blockHeight: number;
  detectedAt: string;
  age: string;
  assignee: string | null;
  candidates: { memo: string; account: string; editDistance: number }[];
}

export interface Tenant {
  id: string;
  name: string;
  plan: "Build" | "Scale" | "Enterprise";
  status: "active" | "suspended";
  volume30d: string;
  openRecon: number;
  createdAt: string;
  wallets: number;
  routes: number;
  endpoints: number;
}

export interface CrossTransfer {
  id: string;
  status: TransferStatus;
  tenant: string;
  txHash: string;
  memo: string | null;
  fromAddress: string;
  amountRaw: string;
  assetSymbol: string;
  assetDecimals: number;
  blockHeight: number;
  detectedAt: string;
  age: string;
  reconTouched: boolean;
}

export interface RecentBlock {
  height: number;
  status: "ok" | "retrying";
  transfers: number | null;
  ingestedAgo: string | null;
  durationMs: number | null;
}

export interface FailingEndpoint {
  url: string;
  tenant: string;
  status: "failing" | "retrying" | "healthy";
  success24h: string;
  backlog: number;
  tenantSide: boolean;
}

export interface DeliveryStreamRow {
  event: string;
  tenant: string;
  code: number;
  attempt: number;
  age: string;
}

export interface AuditEntry {
  id: string;
  when: string;
  operator: string;
  action: string;
  tenant: string;
  resource: string;
  before: string;
  after: string;
  note: string;
}
