import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import type { AddressInfo, Server } from "node:net";
import { test } from "node:test";

import { InletApiError, InletClient, verifyTransferProof } from "../src/index.js";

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

  const inlet = new InletClient({ apiKey: "inlet_sandbox_abc", baseUrl: base });
  const page = await inlet.transfers.list({
    walletId: "w-1",
    status: "confirmed",
  });

  assert.deepEqual(page, { items: [] });
  assert.equal(seenAuth, "Bearer inlet_sandbox_abc");
  assert.match(seenUrl, /^\/v1\/transfers\?/);
  assert.match(seenUrl, /wallet_id=w-1/);
  assert.match(seenUrl, /status=confirmed/);
  assert.doesNotMatch(seenUrl, /memo=/); // undefined params are omitted
});

test("non-2xx maps to InletApiError with message and request id", async (t) => {
  const srv = createServer((_req, res) => {
    res.statusCode = 404;
    res.setHeader("Content-Type", "application/json");
    res.setHeader("X-Request-ID", "req-123");
    res.end(JSON.stringify({ error: "wallet not found" }));
  });
  t.after(() => srv.close());
  const base = await listen(srv);

  const inlet = new InletClient({ apiKey: "k", baseUrl: base });
  await assert.rejects(inlet.wallets.get("nope"), (err: unknown) => {
    assert.ok(err instanceof InletApiError);
    assert.equal(err.status, 404);
    assert.equal(err.message, "wallet not found");
    assert.equal(err.requestId, "req-123");
    return true;
  });
});

test("responses are converted from snake_case wire format to the SDK's camelCase types", async (t) => {
  // Mirrors exactly what Go's walletResponse actually serializes
  // (internal/controller/http/wallets.go): id, label, created_at.
  const srv = createServer((req, res) => {
    res.setHeader("Content-Type", "application/json");
    res.end(
      JSON.stringify({
        id: "wal-1",
        label: "Payroll wallet",
        created_at: "2026-07-20T10:00:00Z",
      }),
    );
  });
  t.after(() => srv.close());
  const base = await listen(srv);
  const inlet = new InletClient({ apiKey: "k", baseUrl: base });

  const wallet = await inlet.wallets.get("wal-1");

  // The bug this guards against: a blind `as T` cast leaves wallet.createdAt
  // undefined at runtime even though TypeScript compiles fine, since the
  // wire key is created_at, not createdAt.
  assert.equal(wallet.createdAt, "2026-07-20T10:00:00Z");
  assert.equal(wallet.id, "wal-1");
  assert.equal(wallet.label, "Payroll wallet");
});

test("snake_case conversion is deep, including array items", async (t) => {
  // transfers.list isn't backed by a real Go handler yet, but the
  // conversion itself must already be correct for when it is — this
  // simulates the eventual wire shape (amount_raw, tx_hash, etc.) to prove
  // the fix isn't wallet-specific.
  const srv = createServer((_req, res) => {
    res.setHeader("Content-Type", "application/json");
    res.end(
      JSON.stringify({
        items: [
          {
            tx_hash: "abc123",
            amount_raw:
              "115792089237316195423570985008687907853269984665640564039457584007913129639935",
            event_index: 0,
          },
        ],
      }),
    );
  });
  t.after(() => srv.close());
  const base = await listen(srv);
  const inlet = new InletClient({ apiKey: "k", baseUrl: base });

  const page = await inlet.transfers.list();

  assert.equal(
    (page.items[0] as unknown as { txHash: string }).txHash,
    "abc123",
  );
  // amount_raw must stay a STRING through the transform — uint256 exceeds
  // Number safety, this is the whole point of amounts.ts existing.
  assert.equal(
    typeof (page.items[0] as unknown as { amountRaw: unknown }).amountRaw,
    "string",
  );
  assert.equal(
    (page.items[0] as unknown as { amountRaw: string }).amountRaw,
    "115792089237316195423570985008687907853269984665640564039457584007913129639935",
  );
});

test("depositRoutes.create sends chain in payload, defaulting to stellar", async (t) => {
  let seenBody: unknown;
  let seenUrl = "";
  const srv = createServer(async (req, res) => {
    seenUrl = req.url ?? "";
    let data = "";
    for await (const chunk of req) data += chunk;
    seenBody = JSON.parse(data);
    res.setHeader("Content-Type", "application/json");
    res.statusCode = 201;
    res.end(
      JSON.stringify({
        id: "rte-1",
        address: "GAAA",
        memo_type: "id",
        memo: "1001",
      }),
    );
  });
  t.after(() => srv.close());
  const base = await listen(srv);
  const inlet = new InletClient({ apiKey: "k", baseUrl: base });

  // Default chain
  const r1 = await inlet.depositRoutes.create("w-1");
  assert.deepEqual(seenBody, { chain: "stellar" });
  assert.equal(seenUrl, "/v1/wallets/w-1/deposit-routes");
  assert.equal(r1.id, "rte-1");
  assert.equal(r1.address, "GAAA");
  assert.equal(r1.memo, "1001");

  // Explicit chain
  await inlet.depositRoutes.create("w-1", { chain: "ethereum" });
  assert.deepEqual(seenBody, { chain: "ethereum" });
});

test("transfers.list and transfers.get handle wrapped { data: ... } wire format from API", async (t) => {
  const srv = createServer((req, res) => {
    res.setHeader("Content-Type", "application/json");
    if (req.url?.startsWith("/v1/transfers/tx-1")) {
      res.end(
        JSON.stringify({
          data: {
            id: "tx-1",
            chain: "stellar",
            tx_hash: "0xdeadbeef",
            amount_raw: "5000000",
            status: "confirmed",
          },
        }),
      );
    } else {
      res.end(
        JSON.stringify({
          data: [
            {
              id: "tx-1",
              chain: "stellar",
              tx_hash: "0xdeadbeef",
              amount_raw: "5000000",
              status: "confirmed",
            },
          ],
        }),
      );
    }
  });
  t.after(() => srv.close());
  const base = await listen(srv);
  const inlet = new InletClient({ apiKey: "k", baseUrl: base });

  const list = await inlet.transfers.list();
  assert.equal(list.items.length, 1);
  assert.equal(list.items[0].id, "tx-1");
  assert.equal(list.items[0].txHash, "0xdeadbeef");
  assert.equal(list.data?.[0].id, "tx-1");

  const single = await inlet.transfers.get("tx-1");
  assert.equal(single.id, "tx-1");
  assert.equal(single.txHash, "0xdeadbeef");
  assert.equal(single.amountRaw, "5000000");
});


test("transfers decode the wire format the Go API emits, and prove", async (t) => {
  // Shared with the backend's TestTransferWireFormat, so neither side can drift.
  const wire = readFileSync(
    new URL("../../../fixtures/wire/transfer.json", import.meta.url),
    "utf8",
  );
  const srv = createServer((_req, res) => {
    res.setHeader("Content-Type", "application/json");
    res.end(wire);
  });
  t.after(() => srv.close());
  const inlet = new InletClient({ apiKey: "k", baseUrl: await listen(srv) });

  const got = await inlet.transfers.get("any");
  assert.equal(got.txHash, "8c2f4e9a");
  assert.equal(got.amountRaw, "25000000");
  assert.equal(got.status, "confirmed");
  assert.equal(got.assetIssuer, null);
  assert.equal(got.assetVerified, true);
  assert.equal(got.fromAddress, "GFROM");
  assert.equal(got.toAddress, "GTO");
  assert.equal(got.createdAt, "2026-12-24T10:00:00Z");

  const root = createHash("sha256")
    .update(`stellar|8c2f4e9a|0|GFROM|GTO|25000000|${got.assetId}`)
    .digest("hex");
  assert.equal(await verifyTransferProof(got, [], root), true);
});

test("deposits.find sends the hash and decodes the result", async (t) => {
  let seen = "";
  const srv = createServer(async (req, res) => {
    let body = "";
    for await (const chunk of req) body += chunk;
    seen = `${req.method} ${req.url} ${body}`;
    res.setHeader("Content-Type", "application/json");
    res.end(JSON.stringify({ status: "credited", data: [{ id: "t-1", tx_hash: "ab", amount_raw: "25000000" }] }));
  });
  t.after(() => srv.close());
  const inlet = new InletClient({ apiKey: "k", baseUrl: await listen(srv) });

  const found = await inlet.deposits.find("ab");

  assert.equal(seen, 'POST /v1/deposits/find {"chain":"stellar","tx_hash":"ab"}');
  assert.equal(found.status, "credited");
  assert.equal(found.transfers[0]?.txHash, "ab");
  assert.equal(found.transfers[0]?.amountRaw, "25000000");
});
