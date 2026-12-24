/**
 * Example: Running SDK Quickstart against the Sandbox
 */

import { InletClient } from "../src/index.js";

async function main() {
  const apiKey =
    process.env.INLET_API_KEY ||
    "inlet_sandbox_2849391b6dcebfb55607030dd30e0317";
  const baseUrl = process.env.INLET_BASE_URL || "http://localhost:8080";

  const inlet = new InletClient({ apiKey, baseUrl });

  console.log("1. Creating wallet...");
  const wallet = await inlet.wallets.create({ label: "sandbox-demo-wallet" });
  console.log("Wallet created:", wallet.id);

  console.log("2. Creating deposit route for Stellar...");
  const route = await inlet.depositRoutes.create(wallet.id, {
    chain: "stellar",
  });
  console.log(`Deposit Address: ${route.address}`);
  if (route.memo) {
    console.log(`Deposit Memo (${route.memoType}): ${route.memo}`);
  }

  console.log("3. Querying confirmed transfers...");
  const page = await inlet.transfers.list({
    walletId: wallet.id,
    status: "confirmed",
  });
  console.log(`Found ${page.items.length} transfers`);
}

main().catch(console.error);
