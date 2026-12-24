import assert from "node:assert/strict";
import { test } from "node:test";

import { computeLeaf, verifyProof, verifyTransferProof } from "../src/index.js";
import type { ProofPathEntry } from "../src/index.js";

// INDEPENDENT FIXTURE: computed by a separate Python implementation of
// IMPLEMENTATION.md §7 (3 leaves; odd node promotes; interior nodes hash raw
// 32-byte digests). Locks this implementation to the spec, not to itself.
const L0 = "f5a6d26ec98c0c00df09aaef6843e34230009d7122d5b673d2598062009c0a30";
const L1 = "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c";
const L2 = "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f";
const H01 = "11843697b5b87d49046377a0d30e0ecf017b61a0056b63e1672f658244b87f9d";
const ROOT = "0060f125fb21b56e0cd7a395f934e8b4b29299a0aa66717b69f4dc9627e72237";

const T0 = {
  chain: "stellar",
  txHash: "innerhash01",
  eventIndex: 0,
  fromAddress: "GAAA",
  toAddress: "GBBB",
  amountRaw: "10000000",
  assetId: "asset-xlm",
};

const proofL0: ProofPathEntry[] = [
  { hash: L1, position: "right" },
  { hash: L2, position: "right" },
];
const proofL1: ProofPathEntry[] = [
  { hash: L0, position: "left" },
  { hash: L2, position: "right" },
];
const proofL2: ProofPathEntry[] = [{ hash: H01, position: "left" }];

test("computeLeaf reproduces the fixture leaf", async () => {
  assert.equal(await computeLeaf(T0), L0);
});

test("all three fixture proofs verify against the root", async () => {
  assert.equal(await verifyProof(L0, proofL0, ROOT), true);
  assert.equal(await verifyProof(L1, proofL1, ROOT), true);
  assert.equal(await verifyProof(L2, proofL2, ROOT), true);
});

test("verifyTransferProof: fields -> leaf -> root", async () => {
  assert.equal(await verifyTransferProof(T0, proofL0, ROOT), true);
});

test("tampering is detected", async () => {
  const badRoot = "00" + ROOT.slice(2, 62) + "ff";
  assert.equal(await verifyProof(L0, proofL0, badRoot), false);

  const badSibling: ProofPathEntry[] = [
    { hash: L1.replace(/^3c/, "3d"), position: "right" },
    { hash: L2, position: "right" },
  ];
  assert.equal(await verifyProof(L0, badSibling, ROOT), false);

  const wrongAmount = { ...T0, amountRaw: "10000001" };
  assert.equal(await verifyTransferProof(wrongAmount, proofL0, ROOT), false);
});

test("single-leaf batch: empty path means leaf === root", async () => {
  assert.equal(await verifyProof(L0, [], L0), true);
  assert.equal(await verifyProof(L0, [], ROOT), false);
});
