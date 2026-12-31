// The API's JSON, exactly as sent. fixtures/wire/transfer.json pins Transfer.

export type TransferStatus = "pending" | "confirmed" | "failed" | "orphaned";
export type Env = "sandbox" | "live";
export type Role = "owner" | "developer" | "viewer";

/** The signed-in person and the business they belong to. */
export interface Me {
  id: string;
  email: string;
  name: string;
  role: Role;
  business_name: string;
}

export interface TeamMember {
  id: string;
  email: string;
  name: string;
  role: Role;
  last_login_at: string | null;
  created_at: string;
}

export interface Invite {
  id: string;
  email: string;
  role: Role;
  expires_at: string;
}

export interface Team {
  members: TeamMember[];
  invites: Invite[];
}

export interface ActivityEvent {
  id: string;
  actor_name: string;
  actor_email: string;
  action: string;
  /** What it was done to: a name or an email. */
  detail: string;
  created_at: string;
}

export interface ApiKey {
  id: string;
  /** null for keys Inlet's staff made. */
  name: string | null;
  /** The key's last four characters. */
  hint: string | null;
  environment: "sandbox" | "production";
  active: boolean;
  created_by: string | null;
  created_at: string;
}

export interface DepositRoute {
  id: string;
  chain: string;
  address: string;
  memo_type: string | null;
  memo: string | null;
  active: boolean;
  created_at: string;
}

export interface Wallet {
  id: string;
  label: string | null;
  created_at: string;
  deposit_routes: DepositRoute[];
}

export interface Transfer {
  id: string;
  chain: string;
  deposit_route_id: string | null;
  asset_id: string;
  asset_symbol: string;
  asset_decimals: number;
  /** Tells apart tokens that share a symbol. null for XLM. */
  asset_issuer: string | null;
  /** False until Inlet staff approve the token. */
  asset_verified: boolean;
  tx_hash: string;
  event_index: number;
  outer_tx_hash: string | null;
  from_address: string;
  to_address: string;
  memo_type: string | null;
  memo: string | null;
  /** Base units as a decimal string. Never parse as a float. */
  amount_raw: string;
  status: TransferStatus;
  block_height: number | null;
  block_hash: string | null;
  confirmations: number;
  created_at: string;
}

/** POST /v1/deposits/find. `data` is empty when unrouted. */
export interface FoundDeposit {
  status: "credited" | "unrouted";
  data: Transfer[];
}

/** GET /v1/transfers/:id/proof is the API's one camelCase response. */
export interface TransferProof {
  transferId: string;
  merkleRoot: string;
  proofPath: { hash: string; position: "left" | "right" }[];
  /** The wallet credited, and the salt hashed with it. Absent on older proofs. */
  customerId?: string;
  salt?: string;
  anchorChain?: string;
  anchorTxHash?: string;
  anchorContract?: string;
}

export interface ProofBatch {
  id: string;
  merkle_root: string;
  status: "closed" | "anchored";
  /** Every customer's transfers, as published on-chain. */
  tx_count: number;
  /** Only this customer's. */
  transfer_ids: string[];
  anchor_tx_hash: string | null;
  anchor_contract: string | null;
  closed_at: string | null;
  anchored_at: string | null;
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  active: boolean;
  created_at: string;
}

export interface WebhookEvent {
  id: string;
  event_type: string;
  endpoint_url: string;
  transfer_id: string | null;
  batch_id: string | null;
  status: "pending" | "delivered" | "failed";
  retry_count: number;
  next_retry_at: string | null;
  failure_reason: string | null;
  created_at: string;
}
