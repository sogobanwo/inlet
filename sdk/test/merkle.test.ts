import assert from "node:assert/strict";
import { test } from "node:test";

import { computeLeaf, verifyProof, verifyTransferProof } from "../src/index.js";
import type { ProofPathEntry } from "../src/index.js";

// INDEPENDENT FIXTURE: computed by a separate Python implementation of
// IMPLEMENTATION.md §7 (3 leaves; odd node promotes; interior nodes hash raw
// 32-byte digests). Locks this implementation to the spec, not to itself.
const L0 = "4c0ce30bbc501800887c3128cda0bbde5c548347cd02af7a10598a8b187c77d8";
const L1 = "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c";
const L2 = "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f";
const H01 = "580f58f045802bf40338785dcf527837c5e20328167405a2238d23959826db3c";
const ROOT = "e27941c88c096f64b19f53ced411a375eb13150549e7111cf8a7ba9f57c52ecd";

const T0 = {
  chain: "stellar",
  txHash: "innerhash01",
  eventIndex: 0,
  fromAddress: "GAAA",
  toAddress: "GBBB",
  amountRaw: "10000000",
  assetId: "asset-xlm",
  customerId: "customer-ada",
  salt: "00112233445566778899aabbccddeeff",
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

test("a deposit cannot be claimed for another customer", async () => {
  assert.equal(await verifyTransferProof({ ...T0, customerId: "customer-bob" }, proofL0, ROOT), false);
  await assert.rejects(computeLeaf({ ...T0, salt: undefined }), /together/);
});

test("proofs issued before customers were included still verify", async () => {
  const { customerId: _c, salt: _s, ...old } = T0;
  assert.equal(await computeLeaf(old), "f5a6d26ec98c0c00df09aaef6843e34230009d7122d5b673d2598062009c0a30");
});

test("single-leaf batch: empty path means leaf === root", async () => {
  assert.equal(await verifyProof(L0, [], L0), true);
  assert.equal(await verifyProof(L0, [], ROOT), false);
});
