/**
 * Example: Verifying Merkle Proofs end-to-end
 *
 * Demonstrates reconstructing leaf digests from transfer attributes,
 * hashing up the sibling proof path, and comparing with the batch root.
 */

import { computeLeaf, verifyProof, verifyTransferProof } from "../src/index.js";
import type { LeafFields, ProofPathEntry } from "../src/index.js";

async function main() {
  // Transfer fields matching canonical fixture
  const transfer: LeafFields = {
    chain: "stellar",
    txHash: "innerhash01",
    eventIndex: 0,
    fromAddress: "GAAA",
    toAddress: "GBBB",
    amountRaw: "10000000",
    assetId: "asset-xlm",
  };

  // Proof path entries (siblings ordered from leaf up to root)
  const proofPath: ProofPathEntry[] = [
    {
      hash: "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c",
      position: "right",
    },
    {
      hash: "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f",
      position: "right",
    },
  ];

  const expectedRoot =
    "0060f125fb21b56e0cd7a395f934e8b4b29299a0aa66717b69f4dc9627e72237";

  console.log("Recomputing transfer leaf digest...");
  const leaf = await computeLeaf(transfer);
  console.log(`Leaf: ${leaf}`);

  console.log("Verifying proof path against batch Merkle root...");
  const isValid = await verifyProof(leaf, proofPath, expectedRoot);
  console.log(`Proof path verified: ${isValid}`);

  // Alternatively, use the all-in-one convenience helper:
  const directValid = await verifyTransferProof(transfer, proofPath, expectedRoot);
  console.log(`Direct verification verified: ${directValid}`);

  // Once Milestone 2 lands, verify expectedRoot against the on-chain anchor
  // at proof.anchorTxHash on proof.anchorChain (e.g. Stellar MEMO_HASH).
}

main().catch(console.error);
