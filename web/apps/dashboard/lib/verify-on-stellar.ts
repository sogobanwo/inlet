import {
  Account,
  Contract,
  Keypair,
  TransactionBuilder,
  nativeToScVal,
  rpc,
  scValToNative,
  xdr,
} from "@stellar/stellar-sdk";
import type { Transfer, TransferProof } from "./types";
import { stellar } from "./stellar";

/** What the contract hashes. */
export type ProvenFields = Pick<
  Transfer,
  "amount_raw" | "asset_id" | "chain" | "event_index" | "from_address" | "to_address" | "tx_hash"
>;

export type ProvenBy = Pick<
  TransferProof,
  "anchorContract" | "merkleRoot" | "proofPath" | "customerId" | "salt"
>;

export interface Anchor {
  ledger: number;
  /** When the batch was published, in seconds since 1970. */
  timestamp: number;
  txCount: number;
}

/**
 * Asks the proof-registry contract whether a transfer, credited to the proof's
 * customer, is in a published batch.
 * Returns when the batch was published, or null if the contract rejects it.
 *
 * Runs in the browser and calls a public Stellar RPC node directly, so the
 * answer does not depend on Inlet. It is a simulation: no key, no fee.
 */
export async function verifyOnStellar(t: ProvenFields, proof: ProvenBy): Promise<Anchor | null> {
  if (!proof.anchorContract) throw new Error("This batch has not been published yet.");

  const root = xdr.ScVal.scvBytes(hexToBytes(proof.merkleRoot));
  const text: Record<string, string> = {
    amount_raw: t.amount_raw,
    asset_id: t.asset_id,
    chain: t.chain,
    from_address: t.from_address,
    to_address: t.to_address,
    tx_hash: t.tx_hash,
    // Older proofs live in the first registry, which has no such fields.
    ...(proof.customerId && proof.salt && { customer_id: proof.customerId, salt: proof.salt }),
  };
  const transfer = nativeToScVal(
    { ...text, event_index: t.event_index },
    {
      type: {
        ...Object.fromEntries(Object.keys(text).map((k) => [k, ["symbol", "string"]])),
        event_index: ["symbol", "u32"],
      },
    },
  );
  const path = xdr.ScVal.scvVec(
    proof.proofPath.map((step) =>
      nativeToScVal(
        { hash: hexToBytes(step.hash), left: step.position === "left" },
        { type: { hash: ["symbol", "bytes"], left: ["symbol", "bool"] } },
      ),
    ),
  );

  // Simulation never checks the source account, so a random one is fine.
  const source = new Account(Keypair.random().publicKey(), "0");
  const tx = new TransactionBuilder(source, { fee: "100", networkPassphrase: stellar.passphrase })
    .addOperation(new Contract(proof.anchorContract).call("verify", root, transfer, path))
    .setTimeout(30)
    .build();

  const result = await new rpc.Server(stellar.rpcUrl).simulateTransaction(tx);
  if (rpc.Api.isSimulationError(result)) throw new Error(result.error);
  if (!result.result) throw new Error("Stellar returned no result.");

  const anchor = scValToNative(result.result.retval) as
    | { ledger: number; timestamp: bigint; tx_count: number }
    | null
    | undefined;
  return anchor
    ? { ledger: anchor.ledger, timestamp: Number(anchor.timestamp), txCount: anchor.tx_count }
    : null;
}

function hexToBytes(hex: string): Uint8Array {
  if (!/^[0-9a-f]{64}$/i.test(hex)) throw new Error("The proof contains an invalid hash.");
  return Uint8Array.from({ length: 32 }, (_, i) => parseInt(hex.slice(i * 2, i * 2 + 2), 16));
}
