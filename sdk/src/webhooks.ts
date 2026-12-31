/**
 * Webhook signature verification (IMPLEMENTATION.md §8).
 *
 * Header: X-Inlet-Signature: t=<unix>, v1=<hex hmac-sha256(secret, "<t>." + body)>
 *
 * MUST be fed the RAW request body bytes — a re-serialized JSON.parse round
 * trip will not byte-match what was signed. Server-side only (node:crypto).
 */
import { createHmac, timingSafeEqual } from "node:crypto";

import { snakeToCamelDeep } from "./casing.js";
import { WebhookVerificationError } from "./errors.js";

export const DEFAULT_TOLERANCE_SECONDS = 300;

/** Hex HMAC-SHA256 over `<ts>.` + payload mirrors Go usecase.Sign. */
export function signPayload(
  secret: string,
  timestamp: number,
  payload: string | Uint8Array,
): string {
  const mac = createHmac("sha256", secret);
  mac.update(`${timestamp}.`);
  mac.update(payload);
  return mac.digest("hex");
}

/** Renders the header value mirrors Go usecase.SignatureHeader. */
export function signatureHeader(
  secret: string,
  timestamp: number,
  payload: string | Uint8Array,
): string {
  return `t=${timestamp}, v1=${signPayload(secret, timestamp, payload)}`;
}

export interface VerifyOptions {
  toleranceSeconds?: number;
  /** Unix seconds "now" injectable for tests. */
  now?: number;
}

/** Verifies a signature header; throws WebhookVerificationError on failure. */
export function verifySignature(
  payload: string | Uint8Array,
  header: string,
  secret: string,
  opts: VerifyOptions = {},
): { timestamp: number } {
  const tolerance = opts.toleranceSeconds ?? DEFAULT_TOLERANCE_SECONDS;
  const now = opts.now ?? Math.floor(Date.now() / 1000);

  let t: number | undefined;
  let v1: string | undefined;
  for (const part of header.split(",")) {
    const [k, v] = part.trim().split("=", 2);
    if (k === "t") t = Number(v);
    if (k === "v1") v1 = v;
  }
  if (t === undefined || !Number.isFinite(t) || !v1) {
    throw new WebhookVerificationError("malformed signature header");
  }
  if (!/^[0-9a-f]{64}$/.test(v1)) {
    throw new WebhookVerificationError("malformed v1 signature");
  }
  const expected = Buffer.from(signPayload(secret, t, payload), "hex");
  const given = Buffer.from(v1, "hex");
  if (expected.length !== given.length || !timingSafeEqual(expected, given)) {
    throw new WebhookVerificationError("signature mismatch");
  }
  if (Math.abs(now - t) > tolerance) {
    throw new WebhookVerificationError("timestamp outside tolerance");
  }
  return { timestamp: t };
}

/**
 * Verify, then parse the payload. Inlet sends snake_case (`event_type`); keys
 * come back in camelCase (`eventType`), matching `WebhookEvent`.
 */
export function constructEvent<T = unknown>(
  payload: string | Uint8Array,
  header: string,
  secret: string,
  opts: VerifyOptions = {},
): T {
  verifySignature(payload, header, secret, opts);
  const text =
    typeof payload === "string"
      ? payload
      : Buffer.from(payload).toString("utf8");
  return snakeToCamelDeep(JSON.parse(text)) as T;
}
