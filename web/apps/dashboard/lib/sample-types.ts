// Mirrors inlet-stellar types; kept local so the app builds without the SDK dist.

export type TransferStatus = "pending" | "confirmed" | "failed" | "orphaned";
export type MemoType = "text" | "id" | "hash" | "return" | "dest_tag";
export type Env = "sandbox" | "live";

export interface Wallet {
  id: string;
  label: string;
  createdAt: string;
  routeCount: number;
  status: "active";
}

export interface DepositRoute {
  id: string;
  walletId: string;
  walletLabel: string;
  address: string;
  memo: string;
  memoType: MemoType;
  active: boolean;
  createdAt: string;
}

export interface Transfer {
  id: string;
  chain: string;
  txHash: string;
  eventIndex: number;
  outerTxHash: string | null;
  fromAddress: string;
  toAddress: string;
  memoType: MemoType | null;
  /** null = unrouted; the deposit carried no matching memo. */
  memo: string | null;
  amountRaw: string;
  assetSymbol: string;
  assetDecimals: number;
  status: TransferStatus;
  blockHeight: number | null;
  blockHash: string | null;
  confirmations: number;
  requiredConfirmations: number;
  walletId: string;
  detectedAt: string;
  confirmedAt: string | null;
  /** Relative label for the feed ("2s", "1m"). */
  age: string;
  proof: TransferProofSummary | null;
}

export interface TransferProofSummary {
  merkleRoot: string;
  pathLength: number;
}

export interface ProofBatch {
  root: string;
  transferCount: number;
  status: "anchored" | "pending";
  createdAt: string;
  sample: { txHash: string; memo: string | null; amount: string }[];
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  status: "active" | "disabled";
  createdAt: string;
}

export type DeliveryEvent = "transfer.confirmed" | "transfer.pending" | "transfer.failed";

export interface Delivery {
  id: string;
  event: DeliveryEvent;
  transferRef: string;
  code: number;
  attempts: number;
  nextRetry: string | null;
  payload: { event: DeliveryEvent; memo: string | null; amount_raw: string };
  signature: string;
  attemptLog: { n: number; result: string; tone: "ok" | "warn" | "err" }[];
}

export interface ApiKey {
  id: string;
  name: string;
  prefix: string;
  createdAt: string;
  lastUsed: string;
}

export interface Member {
  name: string;
  email: string;
  role: "owner" | "developer" | "viewer";
}
