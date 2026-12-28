/**
 * Client-side Merkle proof verification (IMPLEMENTATION.md §7, FR-MRK-2/3).
 *
 * leaf  = SHA-256("<chain>|<tx_hash>|<event_index>|<from>|<to>|<amount_raw>|<asset_id>|<customer_id>|<salt>")
 *         (proofs issued before customers were included end at <asset_id>)
 * node  = SHA-256(rawBytes(left) || rawBytes(right))   — raw digests, not hex text
 * Odd nodes promote (no duplication). Block coordinates are deliberately NOT
 * part of the leaf, so post-anchor re-mines cannot invalidate proofs.
 *
 * Uses WebCrypto (async) so it runs in Node 18+ and browsers alike.
 */
import type { ProofPathEntry } from "./types.js";

export interface LeafFields {
  chain: string;
  txHash: string;
  eventIndex: number;
  fromAddress?: string;
  toAddress?: string;
  from?: string;
  to?: string;
  /** Base-unit decimal string, exactly as stored/returned by the API. */
  amountRaw: string;
  assetId: string;
  /** The wallet the deposit was credited to. From the proof, with `salt`. */
  customerId?: string;
  /** Random per deposit, so the customer cannot be guessed. From the proof. */
  salt?: string;
}

function hexToBytes(hex: string): Uint8Array {
  if (!/^[0-9a-fA-F]{64}$/.test(hex)) throw new Error(`merkle: not a 32-byte hex digest: ${hex}`);
  const out = new Uint8Array(32);
  for (let i = 0; i < 32; i++) out[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  return out;
}

function bytesToHex(bytes: Uint8Array): string {
  let s = "";
  for (const b of bytes) s += b.toString(16).padStart(2, "0");
  return s;
}

async function sha256Hex(data: Uint8Array): Promise<string> {
  const digest = await globalThis.crypto.subtle.digest("SHA-256", data);
  return bytesToHex(new Uint8Array(digest));
}

/** Recomputes the leaf digest from transfer fields (hex, lowercase). */
export async function computeLeaf(f: LeafFields): Promise<string> {
  const from = f.fromAddress ?? f.from ?? "";
  const to = f.toAddress ?? f.to ?? "";
  if (!f.customerId !== !f.salt) throw new Error("merkle: customerId and salt must be given together");
  const parts = [f.chain, f.txHash, String(f.eventIndex), from, to, f.amountRaw, f.assetId];
  if (f.customerId && f.salt) parts.push(f.customerId, f.salt);
  return sha256Hex(new TextEncoder().encode(parts.join("|")));
}

/**
 * Folds proofPath from a leaf up to a root. `position` is where the SIBLING
 * sits: "left" -> parent = H(sibling || current); "right" -> H(current || sibling).
 * An empty path is a single-leaf batch: leaf must equal root.
 */
export async function verifyProof(leaf: string, proofPath: ProofPathEntry[], root: string): Promise<boolean> {
  let current = leaf.toLowerCase();
  for (const step of proofPath) {
    const sibling = step.hash.toLowerCase();
    const [l, r] = step.position === "left" ? [sibling, current] : [current, sibling];
    const joined = new Uint8Array(64);
    joined.set(hexToBytes(l), 0);
    joined.set(hexToBytes(r), 32);
    current = await sha256Hex(joined);
  }
  return current === root.toLowerCase();
}

/** Convenience: recompute the leaf from fields, then verify the path. */
export async function verifyTransferProof(
  fields: LeafFields,
  proofPath: ProofPathEntry[],
  root: string,
): Promise<boolean> {
  return verifyProof(await computeLeaf(fields), proofPath, root);
}
