# @wsp/sdk

TypeScript SDK for the WSP platform. Zero runtime dependencies: the HTTP
client uses global `fetch` (Node 18+ / browsers), webhook verification uses
`node:crypto` (server-side by nature), and Merkle verification uses WebCrypto
`subtle` (works in Node and browsers, hence async).

```ts
import { WspClient } from "@wsp/sdk";

const wsp = new WspClient({ apiKey: process.env.WSP_API_KEY! });

const wallet = await wsp.wallets.create({ label: "user-42" });
const route  = await wsp.depositRoutes.create(wallet.id, {});
// -> show route.address + route.memoType/route.memo to the end user, verbatim.

const page = await wsp.transfers.list({ walletId: wallet.id, status: "confirmed" });
```

## Webhooks (verify before trusting)

Verification needs the RAW request body — configure your framework accordingly
(Express: `express.raw({ type: "application/json" })`). Signatures follow
`X-WSP-Signature: t=<unix>, v1=<hex hmac-sha256>` with a 300s default
timestamp tolerance (IMPLEMENTATION.md §8).

```ts
import { constructEvent, WebhookVerificationError } from "@wsp/sdk";

app.post("/wsp-webhook", express.raw({ type: "application/json" }), (req, res) => {
  try {
    const event = constructEvent(req.body, req.get("X-WSP-Signature") ?? "", secret);
    // event.event_type === "tx.confirmed" ...
    res.sendStatus(200);
  } catch (e) {
    if (e instanceof WebhookVerificationError) return res.sendStatus(400);
    throw e;
  }
});
```

## Merkle proofs (trust, then verify anyway)

```ts
import { verifyTransferProof } from "@wsp/sdk";

const proof = await wsp.transfers.proof(transferId);
const ok = await verifyTransferProof(
  { chain: "stellar", txHash: t.txHash, eventIndex: t.eventIndex,
    fromAddress: t.fromAddress, toAddress: t.toAddress,
    amountRaw: t.amountRaw, assetId: t.assetId },
  proof.proofPath,
  proof.merkleRoot,
); // then confirm merkleRoot on-chain at proof.anchorTxHash
```

## Amounts

`amount_raw` is a base-unit decimal STRING (uint256 exceeds JS number safety).
Use the BigInt helpers — never `parseFloat`:

```ts
import { formatBaseUnits, parseToBaseUnits } from "@wsp/sdk";
formatBaseUnits("25000000", 7);  // "2.5"  (XLM)
parseToBaseUnits("1.5", 18);     // "1500000000000000000" (wei)
```
