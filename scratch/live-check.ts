import { InletApiError, InletClient } from "../src/index.js";

async function main() {
  const rawKey = process.env.RAW_KEY;
  if (!rawKey) {
    throw new Error(
      "set RAW_KEY first (see scripts/seed-sdk-test-key.sh output)",
    );
  }

  const clientA = new InletClient({
    apiKey: rawKey,
    baseUrl: "http://localhost:8080",
  });

  // --- Test Case 1: Create / Get Round-Trip ---
  console.log("--- Test 1: Happy Path (Create & Get) ---");
  console.log("Creating wallet...");
  const wallet = await clientA.wallets.create({ label: "Live SDK check" });
  console.log(wallet);

  if (typeof wallet.createdAt !== "string" || !wallet.createdAt) {
    throw new Error(
      "REGRESSION: wallet.createdAt is missing — snake_case fix did not apply",
    );
  }

  console.log("Fetching it back...");
  const fetched = await clientA.wallets.get(wallet.id);
  console.log(fetched);

  if (fetched.id !== wallet.id) {
    throw new Error(
      `round-trip mismatch: created ${wallet.id}, fetched ${fetched.id}`,
    );
  }
  console.log(
    "✓ Test 1 Passed: create/get round-trip OK, createdAt correctly populated\n",
  );

  // --- Test Case 2: Cross-Tenant Isolation Check ---
  console.log("--- Test 2: Cross-Tenant Isolation (No Existence Leaks) ---");

  const otherKey = process.env.OTHER_RAW_KEY;
  if (!otherKey) {
    throw new Error(
      "set OTHER_RAW_KEY to a second tenant's key — falling back to a garbage key tests auth rejection, not cross-tenant isolation",
    );
  }
  const clientB = new InletClient({
    // Use a secondary provided key or fall back to an invalid key to simulate a distinct tenant
    apiKey: otherKey || "inlet_sandbox_00000000000000000000000000000000",
    baseUrl: "http://localhost:8080",
  });

  console.log("--- Test 3: Webhook Endpoint Create/Deactivate ---");
  console.log("Creating webhook endpoint...");
  const endpoint = await clientA.webhookEndpoints.create({
    url: "https://example.com/webhook-receiver",
  });
  console.log(endpoint);

  if (!endpoint.signingSecret || typeof endpoint.signingSecret !== "string") {
    throw new Error(
      "REGRESSION: endpoint.signingSecret is missing check the JSON field name matches the SDK's snake_case->camelCase transform",
    );
  }
  if (!endpoint.signingSecret.startsWith("whsec_")) {
    throw new Error(`unexpected secret shape: ${endpoint.signingSecret}`);
  }

  console.log("Deactivating it...");
  await clientA.webhookEndpoints.deactivate(endpoint.id);

  console.log(
    "✓ Test 3 Passed: webhook endpoint created with a real signingSecret, deactivated cleanly",
  );

  try {
    console.log(`Attempting to fetch Wallet (${wallet.id}) as Tenant B...`);
    await clientB.wallets.get(wallet.id);
    throw new Error(
      "FAIL: Cross-tenant fetch succeeded! Expected a 404 error.",
    );
  } catch (err) {
    if (!(err instanceof InletApiError)) throw err;
    if (err.status === 404) {
      console.log(
        "✓ Test 2 Passed: Cross-tenant fetch returned 404 Not Found (no existence leak)",
      );
    } else if (err.status === 403) {
      throw new Error(
        "FAIL: Cross-tenant fetch returned 403 Forbidden! Must return 404 to avoid leaking existence.",
      );
    } else {
      throw err;
    }
  }
  console.log("\n🎉 All acceptance criteria passed!");
}

main().catch((err) => {
  console.error("\n✗ FAILED:", err.message || err);
  process.exit(1);
});
