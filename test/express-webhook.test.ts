import assert from "node:assert/strict";
import type { Server } from "node:http";
import type { AddressInfo } from "node:net";
import { test } from "node:test";
import express from "express";

import {
  constructEvent,
  signatureHeader,
  WebhookVerificationError,
} from "../src/index.js";
import type { WebhookEvent, WebhookTransferData } from "../src/index.js";

function listen(app: express.Express): Promise<{ server: Server; url: string }> {
  return new Promise((resolve) => {
    const server = app.listen(0, "127.0.0.1", () => {
      const { port } = server.address() as AddressInfo;
      resolve({ server, url: `http://127.0.0.1:${port}` });
    });
  });
}

test("Copy-paste Express example verified against a sandbox delivery", async (t) => {
  const secret = "whsec_test_sandbox_secret_abcdef1234567890";
  const receivedEvents: Array<WebhookEvent<WebhookTransferData>> = [];

  // Exact Express pattern documented in README & integrator guide:
  const app = express();

  app.post(
    "/inlet-webhook",
    express.raw({ type: "application/json" }),
    (req, res) => {
      try {
        const event = constructEvent<WebhookEvent<WebhookTransferData>>(
          req.body,
          req.get("X-Inlet-Signature") ?? "",
          secret,
        );
        receivedEvents.push(event);
        res.status(200).json({ received: true });
      } catch (e) {
        if (e instanceof WebhookVerificationError) {
          res.status(400).send(`Webhook Error: ${e.message}`);
          return;
        }
        res.status(500).send("Internal Server Error");
      }
    },
  );

  const { server, url } = await listen(app);
  t.after(() => server.close());

  const sandboxPayload: WebhookEvent<WebhookTransferData> = {
    eventType: "tx.confirmed",
    eventId: "evt-sand-001",
    occurredAt: "2026-11-20T14:00:00Z",
    data: {
      transferId: "tr-sand-123",
      chain: "stellar",
      txHash: "7b4c81a2e93b1d5c7f8a9e0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d",
      eventIndex: 0,
      outerTxHash: null,
      asset: { symbol: "XLM", decimals: 7 },
      amountRaw: "25000000",
      from: "GAAA7VCSANDBOX000000000000000000000000000000000000000000",
      to: "GBBB7VCSANDBOX000000000000000000000000000000000000000000",
      memoType: "id",
      memo: "1001",
      walletId: "wal-sand-456",
      depositRouteId: "rte-sand-789",
      blockHeight: 12345,
      confirmations: 1,
    },
  };

  const bodyString = JSON.stringify(sandboxPayload);
  const now = Math.floor(Date.now() / 1000);
  const validHeader = signatureHeader(secret, now, bodyString);

  // 1. Successful sandbox delivery
  const resSuccess = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Inlet-Signature": validHeader,
    },
    body: bodyString,
  });

  assert.equal(resSuccess.status, 200);
  const jsonSuccess = await resSuccess.json();
  assert.deepEqual(jsonSuccess, { received: true });
  assert.equal(receivedEvents.length, 1);
  assert.equal(receivedEvents[0].eventType, "tx.confirmed");
  assert.equal(receivedEvents[0].data.amountRaw, "25000000");
  assert.equal(receivedEvents[0].data.asset?.symbol, "XLM");

  // 2. Tampered body is rejected with 400
  const tamperedBody = JSON.stringify({
    ...sandboxPayload,
    eventId: "evt-tampered",
  });
  const resTampered = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Inlet-Signature": validHeader, // signature for original body, not tampered
    },
    body: tamperedBody,
  });
  assert.equal(resTampered.status, 400);

  // 3. Stale timestamp outside tolerance is rejected with 400
  const staleHeader = signatureHeader(secret, now - 400, bodyString);
  const resStale = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Inlet-Signature": staleHeader,
    },
    body: bodyString,
  });
  assert.equal(resStale.status, 400);

  // 4. Missing or malformed signature header is rejected with 400
  const resMissing = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
    },
    body: bodyString,
  });
  assert.equal(resMissing.status, 400);

  // 5. Wrong secret is rejected with 400
  const wrongSecretHeader = signatureHeader("whsec_wrong_key", now, bodyString);
  const resWrongKey = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Inlet-Signature": wrongSecretHeader,
    },
    body: bodyString,
  });
  assert.equal(resWrongKey.status, 400);
});

test("Express webhook verification also succeeds with express.json({ verify }) buffer capture", async (t) => {
  const secret = "whsec_alternate_buffer_secret_12345678";
  let capturedEvent: WebhookEvent<WebhookTransferData> | null = null;

  interface RequestWithRawBody extends express.Request {
    rawBody?: Buffer;
  }

  const app = express();
  app.use(
    express.json({
      verify: (req: RequestWithRawBody, _res, buf) => {
        req.rawBody = buf;
      },
    }),
  );

  app.post("/inlet-webhook", (req: RequestWithRawBody, res) => {
    try {
      if (!req.rawBody) throw new WebhookVerificationError("missing raw body");
      const event = constructEvent<WebhookEvent<WebhookTransferData>>(
        req.rawBody,
        req.get("X-Inlet-Signature") ?? "",
        secret,
      );
      capturedEvent = event;
      res.sendStatus(200);
    } catch (e) {
      if (e instanceof WebhookVerificationError) {
        res.status(400).send(e.message);
        return;
      }
      res.sendStatus(500);
    }
  });

  const { server, url } = await listen(app);
  t.after(() => server.close());

  const payload = {
    eventType: "tx.confirmed",
    eventId: "evt-verify-opt",
    occurredAt: "2026-11-20T14:00:00Z",
    data: {
      transferId: "tr-1",
      chain: "stellar",
      txHash: "0x123",
      eventIndex: 0,
      asset: { symbol: "XLM", decimals: 7 },
      amountRaw: "10000000",
      from: "GAAA",
      to: "GBBB",
      confirmations: 1,
    },
  };
  const bodyString = JSON.stringify(payload);
  const now = Math.floor(Date.now() / 1000);
  const header = signatureHeader(secret, now, bodyString);

  const res = await fetch(`${url}/inlet-webhook`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Inlet-Signature": header,
    },
    body: bodyString,
  });

  assert.equal(res.status, 200);
  assert.equal((capturedEvent as WebhookEvent<WebhookTransferData> | null)?.eventId, "evt-verify-opt");
});
