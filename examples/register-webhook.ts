/**
 * Helper: Register a webhook endpoint with the Inlet backend
 *
 * Usage:
 *   WEBHOOK_URL="https://your-ngrok.ngrok-free.dev/inlet-webhook" pnpm exec tsx examples/register-webhook.ts
 */

import { InletClient } from "../src/index.js";

async function main() {
  const apiKey =
    process.env.INLET_API_KEY ||
    "inlet_sandbox_182c6e25b62af5286ad948faad441ddd";
  const baseUrl = process.env.INLET_BASE_URL || "http://localhost:8080";
  const webhookUrl =
    process.env.WEBHOOK_URL ||
    process.argv[2] ||
    "https://boston-funnelform-balsamically.ngrok-free.dev/inlet-webhook";

  const cleanUrl = webhookUrl.trim();

  if (!cleanUrl.startsWith("https://")) {
    console.error("Error: Webhook URL must begin with https:// (required by Inlet)");
    process.exit(1);
  }

  const inlet = new InletClient({ apiKey, baseUrl });

  console.log(`Registering webhook endpoint: ${cleanUrl}`);
  const endpoint = await inlet.webhookEndpoints.create({ url: cleanUrl });

  console.log("\n Webhook endpoint created successfully!");
  console.log(`Endpoint ID:    ${endpoint.id}`);
  console.log(`Signing Secret: ${endpoint.signingSecret}`);
  console.log("\n👉 Save this signing secret! Pass it to your webhook receiver as INLET_WEBHOOK_SECRET.");
}

main().catch((err) => {
  console.error("Failed to register webhook endpoint:", err.message || err);
  process.exit(1);
});
