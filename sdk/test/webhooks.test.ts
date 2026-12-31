import assert from "node:assert/strict";
import { test } from "node:test";

import {
  WebhookVerificationError,
  constructEvent,
  signatureHeader,
  verifySignature,
} from "../src/index.js";
import type { WebhookEvent } from "../src/index.js";

// CROSS-LANGUAGE FIXTURE: produced by the Go implementation
// (internal/usecase/webhook.go: SignatureHeader("whsec_test", 1752489600,
// []byte(`{"demo":true}`))). If this test fails, the two implementations
// have diverged — that is the bug, whichever side changed.
const GO_HEADER =
  "t=1752489600, v1=09cf2b5baf762cbfa3c0cb24e1429e2ff3b71aa128f5a97200c1721991aadc15";
const SECRET = "whsec_test";
const BODY = '{"demo":true}';
const TS = 1752489600;

test("signatureHeader matches the Go implementation byte-for-byte", () => {
  assert.equal(signatureHeader(SECRET, TS, BODY), GO_HEADER);
});

test("verifySignature accepts the Go-signed header within tolerance", () => {
  const { timestamp } = verifySignature(BODY, GO_HEADER, SECRET, {
    now: TS + 50,
  });
  assert.equal(timestamp, TS);
});

test("constructEvent verifies then parses", () => {
  const evt = constructEvent<{ demo: boolean }>(BODY, GO_HEADER, SECRET, {
    now: TS,
  });
  assert.equal(evt.demo, true);
});

test("tampered body is rejected", () => {
  assert.throws(
    () => verifySignature('{"demo":false}', GO_HEADER, SECRET, { now: TS }),
    WebhookVerificationError,
  );
});

test("wrong secret is rejected", () => {
  assert.throws(
    () => verifySignature(BODY, GO_HEADER, "whsec_other", { now: TS }),
    WebhookVerificationError,
  );
});

test("stale timestamp is rejected beyond tolerance", () => {
  assert.throws(
    () => verifySignature(BODY, GO_HEADER, SECRET, { now: TS + 400 }),
    WebhookVerificationError,
  );
  // ...but a custom tolerance can allow it.
  verifySignature(BODY, GO_HEADER, SECRET, {
    now: TS + 400,
    toleranceSeconds: 600,
  });
});

test("malformed headers are rejected", () => {
  assert.throws(
    () => verifySignature(BODY, "", SECRET),
    WebhookVerificationError,
  );
  assert.throws(
    () => verifySignature(BODY, "t=abc, v1=zz", SECRET),
    WebhookVerificationError,
  );
  assert.throws(
    () => verifySignature(BODY, `t=${TS}, v1=deadbeef`, SECRET),
    WebhookVerificationError,
  );
});

test("constructEvent reads the payload Inlet really sends", () => {
  // Field names from webhookEnvelope in backend/internal/repo/postgres.go.
  const body = JSON.stringify({
    event_type: "tx.confirmed",
    event_id: "e-1",
    occurred_at: "2026-01-01T00:00:00Z",
    data: { transfer_id: "t-1", wallet_id: "w-1", amount_raw: "250000000", asset: { symbol: "XLM", decimals: 7 } },
  });
  const event = constructEvent<WebhookEvent>(body, signatureHeader(SECRET, 1_000, body), SECRET, { now: 1_000 });
  assert.equal(event.eventType, "tx.confirmed");
  assert.equal(event.data.transferId, "t-1");
  assert.equal(event.data.walletId, "w-1");
  assert.equal(event.data.amountRaw, "250000000");
});
