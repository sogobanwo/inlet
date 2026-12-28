export const VERSION = "0.1.0";

export { InletClient } from "./client.js";
export type { InletClientOptions } from "./client.js";
export { InletApiError, WebhookVerificationError } from "./errors.js";
export {
  DEFAULT_TOLERANCE_SECONDS,
  constructEvent,
  signPayload,
  signatureHeader,
  verifySignature,
} from "./webhooks.js";
export type { VerifyOptions } from "./webhooks.js";
export { computeLeaf, verifyProof, verifyTransferProof } from "./merkle.js";
export type { LeafFields } from "./merkle.js";
export { formatBaseUnits, parseToBaseUnits } from "./amounts.js";
export type {
  CreateDepositRouteParams,
  DepositRoute,
  FoundDeposit,
  ListTransfersParams,
  MemoType,
  ProofPathEntry,
  Transfer,
  TransferProof,
  TransferStatus,
  Wallet,
  WebhookEndpoint,
  WebhookEvent,
  WebhookTransferData,
} from "./types.js";
