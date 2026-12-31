// The staff API's JSON, exactly as sent.

export type Role = "superadmin" | "ops" | "support" | "read_only";
export type KycStatus = "pending" | "verified" | "rejected";

export interface Member {
  id: string;
  email: string;
  display_name: string | null;
  role: Role;
  active: boolean;
  last_login_at: string | null;
  created_at: string;
}

interface Amount {
  asset_decimals: number;
  /** null for XLM. */
  asset_issuer: string | null;
  asset_verified: boolean;
  /** Base units as a decimal string. Never parse as a float. */
  amount_raw: string;
}

export interface Unmatched extends Amount {
  transaction_id: string;
  chain: string;
  address: string;
  from_address: string;
  tx_hash: string;
  memo_type?: string;
  memo?: string;
  /** Set when the address and the memo name different customers. */
  muxed_id?: string;
  symbol: string;
  created_at: string;
  case_id?: string;
}

export interface Transfer extends Amount {
  id: string;
  chain: string;
  asset_symbol: string;
  tx_hash: string;
  from_address: string;
  to_address: string;
  memo_type: string | null;
  memo: string | null;
  status: "pending" | "confirmed" | "failed" | "orphaned";
  block_height: number | null;
  created_at: string;
  routed: boolean;
  customer_id: string | null;
  customer_email: string | null;
  wallet_label: string | null;
}

export interface Route {
  id: string;
  memo: string | null;
  active: boolean;
  wallet_id: string;
  wallet_label: string | null;
  customer_email: string;
}

export interface Token {
  id: string;
  chain: string;
  symbol: string;
  issuer: string | null;
  decimals: number;
  verified: boolean;
  transfer_count: number;
  created_at: string;
}

export interface Customer {
  id: string;
  email: string;
  org_name?: string;
  kyc_status: KycStatus;
  created_at: string;
}

export interface ApiKey {
  id: string;
  environment: "sandbox" | "production";
  active: boolean;
  created_at: string;
}

export interface Address {
  id: string;
  chain_id: string;
  chain: string;
  address: string;
  active: boolean;
  route_count: number;
  created_at: string;
}

export interface ChainHealth {
  chain_id: string;
  name: string;
  active: boolean;
  sync_status: string;
  last_processed_height: number;
  cursor_age_seconds: number;
  pending_transfers: number;
  unrouted_transfers: number;
  last_error?: string;
}

export interface WebhookHealth {
  endpoint_id: string;
  owner_email: string;
  url: string;
  active: boolean;
  pending: number;
  failed: number;
  delivered: number;
  oldest_pending_age_seconds?: number;
}

export interface AuditEntry {
  id: string;
  action: string;
  entity_type: string | null;
  entity_id: string | null;
  detail: unknown;
  admin_email: string;
  created_at: string;
}
