/**
 * Example: Verifying Inlet Webhooks with Express
 *
 * Gotcha Note: Signature verification requires the unparsed, raw request body.
 * Mount `express.raw({ type: "application/json" })` on this specific endpoint
 * before any global body parser transforms the incoming payload.
 */

import express from "express";
import { constructEvent, WebhookVerificationError } from "../src/index.js";
import type { WebhookEvent, WebhookTransferData } from "../src/index.js";

const app = express();
const port = process.env.PORT || 3005;
const webhookSecret = process.env.INLET_WEBHOOK_SECRET || "whsec_demo_secret";

app.post(
  "/inlet-webhook",
  express.raw({ type: "application/json" }),
  (req, res) => {
    const signature = req.get("X-Inlet-Signature") ?? "";

    try {
      const event = constructEvent<WebhookEvent<WebhookTransferData>>(
        req.body,
        signature,
        webhookSecret,
      );

      console.log(`Received verified event: ${event.eventType} [${event.eventId}]`);

      if (event.eventType === "tx.confirmed") {
        const transfer = event.data;
        console.log(`Deposit confirmed for transfer ${transfer.transferId}`);
        console.log(`Asset: ${transfer.asset?.symbol}, Amount: ${transfer.amountRaw}`);
      }

      res.status(200).json({ received: true });
    } catch (err) {
      if (err instanceof WebhookVerificationError) {
        console.error("Signature verification failed:", err.message);
        res.status(400).send(`Verification failed: ${err.message}`);
        return;
      }
      console.error("Error processing webhook:", err);
      res.status(500).send("Internal Server Error");
    }
  },
);

if (process.env.NODE_ENV !== "test") {
  app.listen(port, () => {
    console.log(`Inlet webhook receiver listening on port ${port}`);
  });
}

export { app };
