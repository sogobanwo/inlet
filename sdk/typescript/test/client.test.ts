import assert from "node:assert/strict";
import { createServer } from "node:http";
import type { AddressInfo, Server } from "node:net";
import { test } from "node:test";

import { WspApiError, WspClient } from "../src/index.js";

function listen(srv: Server): Promise<string> {
  return new Promise((resolve) => {
    srv.listen(0, "127.0.0.1", () => {
      const { port } = srv.address() as AddressInfo;
      resolve(`http://127.0.0.1:${port}`);
    });
  });
}

test("client sends bearer auth and builds query params", async (t) => {
  let seenAuth = "";
  let seenUrl = "";
  const srv = createServer((req, res) => {
    seenAuth = req.headers.authorization ?? "";
    seenUrl = req.url ?? "";
    res.setHeader("Content-Type", "application/json");
    res.end(JSON.stringify({ items: [] }));
  });
  t.after(() => srv.close());
  const base = await listen(srv);

  const wsp = new WspClient({ apiKey: "wsp_sandbox_abc", baseUrl: base });
  const page = await wsp.transfers.list({ walletId: "w-1", status: "confirmed" });

  assert.deepEqual(page, { items: [] });
  assert.equal(seenAuth, "Bearer wsp_sandbox_abc");
  assert.match(seenUrl, /^\/v1\/transfers\?/);
  assert.match(seenUrl, /wallet_id=w-1/);
  assert.match(seenUrl, /status=confirmed/);
  assert.doesNotMatch(seenUrl, /memo=/); // undefined params are omitted
});

test("non-2xx maps to WspApiError with message and request id", async (t) => {
  const srv = createServer((_req, res) => {
    res.statusCode = 404;
    res.setHeader("Content-Type", "application/json");
    res.setHeader("X-Request-ID", "req-123");
    res.end(JSON.stringify({ error: "wallet not found" }));
  });
  t.after(() => srv.close());
  const base = await listen(srv);

  const wsp = new WspClient({ apiKey: "k", baseUrl: base });
  await assert.rejects(wsp.wallets.get("nope"), (err: unknown) => {
    assert.ok(err instanceof WspApiError);
    assert.equal(err.status, 404);
    assert.equal(err.message, "wallet not found");
    assert.equal(err.requestId, "req-123");
    return true;
  });
});
