/** Domain types mirroring the v3.1 schema. The schema is authoritative. */

export type TransferStatus = "pending" | "confirmed" | "failed" | "orphaned";

/** Adapter vocabulary is open by design; known values are suggested. */
export type MemoType = "text" | "id" | "hash" | "return" | "dest_tag" | (string & {});

export interface Wallet {
  id: string;
  label?: string | null;
  createdAt: string;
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
  txHash: string;
  eventIndex: number;
  outerTxHash?: string | null;
  fromAddress: string;
  toAddress: string;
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
  anchorChain?: string | null;
  anchorTxHash?: string | null;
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
}
