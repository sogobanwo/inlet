/** Domain types mirroring the v3.1 schema. The schema is authoritative. */

export type TransferStatus = "pending" | "confirmed" | "failed" | "orphaned";

/** Adapter vocabulary is open by design; known values are suggested. */
export type MemoType = "text" | "id" | "hash" | "return" | "dest_tag" | (string & {});

export interface Wallet {
  id: string;
  label?: string | null;
  createdAt: string;
}

export interface CreateDepositRouteParams {
  /** The chain to allocate the route on (e.g. "stellar", "ethereum"). Defaults to "stellar". */
  chain?: string;
}

export interface DepositRoute {
  id: string;
  monitoredAccountId: string;
  chainId: string;
  walletId: string;
  /** The on-chain address to deposit to. */
  address: string;
  /** Show these to the end user VERBATIM — memos are byte-exact identities. */
  memoType?: MemoType | null;
  memo?: string | null;
  active: boolean;
}

export interface Transfer {
  id: string;
  chain: string;
  monitoredAccountId: string;
  /** null = unrouted (reconciliation queue). */
  depositRouteId?: string | null;
  assetId: string;
  assetSymbol?: string;
  assetDecimals?: number;
  /** Tells apart tokens that share a symbol. null for the chain's own coin, such as XLM. */
  assetIssuer?: string | null;
  /**
   * false: anyone could have issued this token, whatever its symbol says. Do not
   * credit it. No `tx.confirmed` webhook is sent for it unless Inlet approves it.
   */
  assetVerified?: boolean;
  txHash: string;
  eventIndex: number;
  outerTxHash?: string | null;
  fromAddress?: string;
  toAddress?: string;
  from?: string;
  to?: string;
  memoType?: MemoType | null;
  memo?: string | null;
  /** Base units as a decimal string — uint256-safe. Never parseFloat this. */
  amountRaw: string;
  status: TransferStatus;
  blockHeight?: number | null;
  blockHash?: string | null;
  confirmations: number;
  createdAt: string;
}

export interface ProofPathEntry {
  /** Hex-encoded 32-byte sibling digest. */
  hash: string;
  /** Which side the SIBLING sits on when hashing up. */
  position: "left" | "right";
}

export interface TransferProof {
  transferId: string;
  merkleRoot: string;
  proofPath: ProofPathEntry[];
  /** The wallet the deposit was credited to. Absent on proofs issued before this was recorded. */
  customerId?: string;
  /** Random value hashed with the customer. Share it only with people who may see this deposit. */
  salt?: string;
  anchorChain?: string | null;
  anchorTxHash?: string | null;
  /** Soroban proof registry holding the root; call its `verify` to check independently. */
  anchorContract?: string | null;
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  /** Returned ONCE at creation; store it — it signs every delivery. */
  signingSecret?: string;
  active: boolean;
}

export interface ListTransfersParams {
  walletId?: string;
  status?: TransferStatus;
  memo?: string;
  limit?: number;
  offset?: number;
}

export interface FoundDeposit {
  /**
   * "credited": the deposit is yours, see `transfers`.
   * "unrouted": it was recorded, but staff must work out whose it is.
   */
  status: "credited" | "unrouted";
  /** Empty when unrouted. */
  transfers: Transfer[];
}

export interface WebhookTransferData {
  transferId: string;
  chain: string;
  txHash: string;
  eventIndex: number;
  outerTxHash?: string | null;
  /** Check `issuer` too: anyone can issue a token called USDC. null for the chain's own coin. */
  asset?: { symbol: string; decimals: number; issuer?: string | null };
  amountRaw: string;
  from: string;
  to: string;
  memoType?: MemoType | null;
  memo?: string | null;
  walletId?: string | null;
  depositRouteId?: string | null;
  blockHeight?: number | null;
  confirmations: number;
}

export interface WebhookEvent<T = WebhookTransferData> {
  eventType: string;
  eventId: string;
  occurredAt: string;
  data: T;
}
