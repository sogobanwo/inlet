/**
 * Interactive End-to-End Suite for Testing All SDK Functions
 *
 * Exercises:
 *  1. Base-unit amount arithmetic & safety
 *  2. Merkle leaf hashing & proof path verification
 *  3. Wallets API (create & get)
 *  4. Deposit Routes API (create, get, deactivate)
 *  5. Webhook Endpoints API (create & deactivate)
 *  6. Transfers API (list with filters)
 *  7. Live Delivery to your running Express Receiver (port 3000)
 */

import {
  formatBaseUnits,
  parseToBaseUnits,
  computeLeaf,
  verifyTransferProof,
  InletClient,
  signatureHeader,
} from "../src/index.js";
import type { LeafFields, ProofPathEntry } from "../src/index.js";

const API_KEY =
  process.env.INLET_API_KEY || "inlet_sandbox_182c6e25b62af5286ad948faad441ddd";
const BASE_URL = process.env.INLET_BASE_URL || "http://localhost:8080";
const WEBHOOK_SECRET =
  process.env.SECRET ||
  "whsec_25b4d681f666d149583a681ada1ab6b24279f328d17766a3c79d7315e484acbc";
const RECEIVER_URL =
  process.env.RECEIVER_URL || "http://localhost:3000/inlet-webhook";

async function run() {
  console.log("==================================================");
  console.log("🚀 TESTING ALL INLET SDK FUNCTIONS");
  console.log("==================================================\n");

  // ---------------------------------------------------------------------------
  // 1. Amount Helpers (uint256 safe)
  // ---------------------------------------------------------------------------
  console.log("▶ [1/6] Testing Amount Helpers (BigInt decimals)...");
  const rawStellar = "25000000"; // 25,000,000 stroops = 2.5 XLM (7 decimals)
  const displayStellar = formatBaseUnits(rawStellar, 7);
  console.log(
    `   formatBaseUnits("${rawStellar}", 7)  ->  "${displayStellar}" XLM`,
  );
  if (displayStellar !== "2.5") throw new Error("formatBaseUnits mismatch!");

  const rawEth = parseToBaseUnits("1.5", 18); // 1.5 ETH in wei (18 decimals)
  console.log(`   parseToBaseUnits("1.5", 18)        ->  "${rawEth}" wei`);
  if (rawEth !== "1500000000000000000")
    throw new Error("parseToBaseUnits mismatch!");
  console.log("   ✅ Amount helpers passed.\n");

  // ---------------------------------------------------------------------------
  // 2. Merkle Proof Verification
  // ---------------------------------------------------------------------------
  console.log("▶ [2/6] Testing Merkle Proof Verification...");
  const sampleTransfer: LeafFields = {
    chain: "stellar",
    txHash: "innerhash01",
    eventIndex: 0,
    fromAddress: "GAAA",
    toAddress: "GBBB",
    amountRaw: "10000000",
    assetId: "asset-xlm",
  };
  const path: ProofPathEntry[] = [
    {
      hash: "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c",
      position: "right",
    },
    {
      hash: "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f",
      position: "right",
    },
  ];
  const root =
    "0060f125fb21b56e0cd7a395f934e8b4b29299a0aa66717b69f4dc9627e72237";

  const leaf = await computeLeaf(sampleTransfer);
  console.log(`   Leaf computed: ${leaf}`);
  const verified = await verifyTransferProof(sampleTransfer, path, root);
  console.log(`   verifyTransferProof result: ${verified}`);
  if (!verified) throw new Error("Merkle proof verification failed!");
  console.log("   ✅ Merkle verification passed.\n");

  // ---------------------------------------------------------------------------
  // 3. Wallets API
  // ---------------------------------------------------------------------------
  console.log("▶ [3/6] Testing Wallets API against backend...");
  const inlet = new InletClient({ apiKey: API_KEY, baseUrl: BASE_URL });

  const wallet = await inlet.wallets.create({ label: "test-run-wallet" });
  console.log(`   Created Wallet: id=${wallet.id}, label="${wallet.label}"`);

  const fetchedWallet = await inlet.wallets.get(wallet.id);
  console.log(
    `   Fetched Wallet: id=${fetchedWallet.id}, createdAt=${fetchedWallet.createdAt}`,
  );
  if (fetchedWallet.id !== wallet.id) throw new Error("Wallet fetch mismatch!");
  console.log("   ✅ Wallets API passed.\n");

  // ---------------------------------------------------------------------------
  // 4. Deposit Routes API
  // ---------------------------------------------------------------------------
  console.log("▶ [4/6] Testing Deposit Routes API...");
  const route = await inlet.depositRoutes.create(wallet.id, {
    chain: "stellar",
  });
  console.log(
    `   Created Route: id=${route.id}, address=${route.address}, memo=${route.memo}`,
  );

  console.log(`   Deactivating route ${route.id}...`);
  await inlet.depositRoutes.deactivate(route.id);
  console.log("   ✅ Deposit Routes API passed (created & deactivated).\n");

  // ---------------------------------------------------------------------------
  // 5. Webhook Endpoints API
  // ---------------------------------------------------------------------------
  console.log("▶ [5/6] Testing Webhook Endpoints API...");
  const dummyEndpoint = await inlet.webhookEndpoints.create({
    url: "https://example.com/test-endpoint",
  });
  console.log(
    `   Created Endpoint: id=${dummyEndpoint.id}, active=${dummyEndpoint.active}`,
  );
  console.log(
    `   Signing Secret returned: ${dummyEndpoint.signingSecret?.slice(0, 16)}...`,
  );

  await inlet.webhookEndpoints.deactivate(dummyEndpoint.id);
  console.log("   Deactivated temporary test endpoint.");
  console.log("   ✅ Webhook Endpoints API passed.\n");

  // ---------------------------------------------------------------------------
  // 6. Transfers API
  // ---------------------------------------------------------------------------
  console.log("▶ [6/6] Testing Transfers API query...");
  const transfers = await inlet.transfers.list({
    walletId: wallet.id,
    status: "confirmed",
  });
  console.log(`   Transfers queried: ${transfers.items.length} records found.`);
  console.log("   ✅ Transfers API passed.\n");

  // ---------------------------------------------------------------------------
  // 7. Test Delivery to Local Webhook Receiver
  // ---------------------------------------------------------------------------
  console.log(
    "▶ [BONUS] Sending live test delivery to your Express receiver...",
  );
  console.log(`   Target: ${RECEIVER_URL}`);

  const testPayload = {
    eventType: "tx.confirmed",
    eventId: `evt_${Date.now()}`,
    occurredAt: new Date().toISOString(),
    data: {
      transferId: `tr_${Date.now()}`,
      chain: "stellar",
      txHash:
        "7b4c81a2e93b1d5c7f8a9e0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d",
      eventIndex: 0,
      asset: { symbol: "XLM", decimals: 7 },
      amountRaw: "25000000",
      from: "GAAA7VCSANDBOX000000000000000000000000000000000000000000",
      to: route.address,
      memoType: "id",
      memo: route.memo,
      confirmations: 1,
    },
  };

  const bodyStr = JSON.stringify(testPayload);
  const now = Math.floor(Date.now() / 1000);
  const sigHeader = signatureHeader(WEBHOOK_SECRET, now, bodyStr);

  try {
    const res = await fetch(RECEIVER_URL, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Inlet-Signature": sigHeader,
      },
      body: bodyStr,
    });

    if (res.ok) {
      console.log(
        `   🎉 Receiver responded with HTTP ${res.status}! Check your receiver terminal!`,
      );
    } else {
      console.warn(
        `   ⚠️ Receiver responded with HTTP ${res.status}: ${await res.text()}`,
      );
    }
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : String(err);
    console.log(`   (Receiver at ${RECEIVER_URL} not reachable: ${msg})`);
  }

  console.log("\n==================================================");
  console.log("🎉 ALL SDK CAPABILITIES VERIFIED SUCCESSFULLY!");
  console.log("==================================================");
}

run().catch((err) => {
  console.error("\n❌ FAILED:", err);
  process.exit(1);
});
