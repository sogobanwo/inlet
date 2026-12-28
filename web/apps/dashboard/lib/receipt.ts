import type { Transfer, TransferProof } from "./types";
import type { ProvenBy, ProvenFields } from "./verify-on-stellar";

/** Everything a customer needs to check their own deposit, and nothing else. */
export interface Receipt {
  transfer: ProvenFields;
  proof: ProvenBy & { customerId: string; salt: string; anchorContract: string };
}

/**
 * A link holding the receipt after the "#". Browsers never send that part to a
 * server, so opening the link does not tell Inlet who is checking what.
 */
export function receiptPath(t: Transfer, p: TransferProof): string | null {
  // The page shows amounts with Stellar's fixed seven decimals.
  if (t.chain !== "stellar" || !p.customerId || !p.salt || !p.anchorContract) return null;
  const receipt: Receipt = {
    transfer: {
      amount_raw: t.amount_raw,
      asset_id: t.asset_id,
      chain: t.chain,
      event_index: t.event_index,
      from_address: t.from_address,
      to_address: t.to_address,
      tx_hash: t.tx_hash,
    },
    proof: {
      anchorContract: p.anchorContract,
      merkleRoot: p.merkleRoot,
      proofPath: p.proofPath,
      customerId: p.customerId,
      salt: p.salt,
    },
  };
  const base64 = btoa(JSON.stringify(receipt));
  return `/receipt#${base64.replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "")}`;
}

/** Null if the link is damaged. Anyone can write a link, so trust no field's type. */
export function parseReceipt(hash: string): Receipt | null {
  try {
    const raw = atob(hash.replace(/^#/, "").replaceAll("-", "+").replaceAll("_", "/"));
    const { transfer: t, proof: p } = JSON.parse(raw) as Receipt;
    const text = [
      t.asset_id,
      t.from_address,
      t.to_address,
      t.tx_hash,
      p.anchorContract,
      p.merkleRoot,
      p.customerId,
      p.salt,
    ];
    const valid =
      text.every((v) => typeof v === "string" && v !== "") &&
      t.chain === "stellar" &&
      /^\d{1,40}$/.test(t.amount_raw) &&
      Number.isInteger(t.event_index) &&
      Array.isArray(p.proofPath) &&
      p.proofPath.every(
        (s) => typeof s.hash === "string" && (s.position === "left" || s.position === "right"),
      );
    return valid ? { transfer: t, proof: p } : null;
  } catch {
    return null;
  }
}
