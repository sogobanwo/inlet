# inlet-stellar

TypeScript SDK for [Inlet](https://inlet.thecodedcoder.xyz), which detects deposits on Stellar, credits each one to the right customer and publishes proof of it.

The hosted API runs on Stellar's **test network**, with test XLM, USDC and EURC.

- No dependencies. Works in Node 18.17 or newer.
- API client, webhook signature checks, proof checks and exact amounts.
- ES modules only: use `import`, not `require`.

## Installation

```bash
npm install inlet-stellar
```

## Quickstart

You need an API key from Inlet. Keep it on your server: anyone who has it can act as you.

```ts
import { InletClient } from "inlet-stellar";

const inlet = new InletClient({ apiKey: process.env.INLET_API_KEY! });
// Running Inlet yourself? Pass baseUrl, or set INLET_BASE_URL.

// 1. Create a customer wallet
const wallet = await inlet.wallets.create({ label: "user-42" });

// 2. Allocate a deposit route for a supported chain (e.g. "stellar")
const route = await inlet.depositRoutes.create(wallet.id, {
  chain: "stellar",
});

// Display address and memo verbatim to the depositor:
console.log(`Deposit Address: ${route.address}`);
if (route.memo) {
  console.log(`Deposit Memo (${route.memoType}): ${route.memo}`);
}

// 3. Query confirmed transfers
const page = await inlet.transfers.list({
  walletId: wallet.id,
  status: "confirmed",
});
console.log(`Confirmed deposits: ${page.items.length}`);

// 4. A customer says they paid, but nothing arrived? Look it up by hash:
const found = await inlet.deposits.find(txHash);
// "credited": found.transfers holds it. "unrouted": waiting for staff review.
```

---

## Webhooks Walkthrough (Verify Before Trusting)

Inlet delivers webhook notifications when transfer events occur (e.g. `tx.confirmed`). Every request carries a cryptographic HMAC-SHA256 signature header:

```
X-Inlet-Signature: t=<unix_timestamp>, v1=<hex_hmac_sha256>
```

### The Raw-Body Gotcha

> **CRITICAL GOTCHA**: Signature verification requires the **raw, unparsed request body bytes**.
>
> If middleware like `express.json()` parses the request first, JavaScript alters whitespace and object key ordering. Calling `JSON.stringify(req.body)` will **not** reproduce the original byte sequence and will fail signature verification.
>
> Use `express.raw({ type: "application/json" })` on your webhook route.

### Copy-Paste Express Receiver

```ts
import express from "express";
import { constructEvent, WebhookVerificationError } from "inlet-stellar";
import type { WebhookEvent, WebhookTransferData } from "inlet-stellar";

const app = express();
const webhookSecret = process.env.INLET_WEBHOOK_SECRET!;

app.post(
  "/inlet-webhook",
  express.raw({ type: "application/json" }),
  (req, res) => {
    const signature = req.get("X-Inlet-Signature") ?? "";

    try {
      // Verifies HMAC signature, checks timestamp tolerance (default 300s), and parses JSON
      const event = constructEvent<WebhookEvent<WebhookTransferData>>(
        req.body,
        signature,
        webhookSecret,
      );

      if (event.eventType === "tx.confirmed") {
        const transfer = event.data;
        console.log(`Transfer ${transfer.transferId} confirmed on ${transfer.chain}`);
        console.log(`Amount: ${transfer.amountRaw} base units of ${transfer.asset?.symbol}`);
      }

      res.status(200).json({ received: true });
    } catch (err) {
      if (err instanceof WebhookVerificationError) {
        console.warn(`Webhook signature rejected: ${err.message}`);
        res.status(400).send(`Invalid signature: ${err.message}`);
        return;
      }
      res.status(500).send("Internal Server Error");
    }
  },
);

app.listen(3000, () => {
  console.log("Webhook receiver listening on port 3000");
});
```

*(If you use global `express.json()`, capture the raw buffer with `express.json({ verify: (req, _res, buf) => { (req as any).rawBody = buf; } })`)*.

---

## Check Which Token Arrived

Anyone can issue a token on Stellar and name it `USDC`. The **issuer** is what makes it real, so check it as well as the symbol before you credit anyone:

```ts
const TEST_USDC = "GBBD47IF6LWK7P7MDEVSCWR7DPUWV3NY3DTQEVFL4NAT4AQH3ZLLFLA5"; // Circle, test network

const { asset } = event.data;
if (asset?.symbol === "USDC" && asset.issuer === TEST_USDC) {
  // Real test USDC. XLM has issuer null.
}
```

Inlet doesn't send `tx.confirmed` for tokens it hasn't verified. They still appear in `transfers.list()`, with `assetVerified: false`. Don't credit those.

---

## Merkle Proofs Walkthrough (Trust, then Verify)

Deposits bundled in settlement batches are committed to cryptographic Merkle trees. You can independently verify that a specific transfer is included in an anchored Merkle root.

### Leaf Calculation

A transfer's leaf digest is deterministic:
```
leaf = SHA-256("<chain>|<tx_hash>|<event_index>|<from>|<to>|<amount_raw>|<asset_id>|<customer_id>|<salt>")
```
`customer_id` is the wallet the deposit was credited to, so a proof cannot be claimed for anyone else. `salt` is random per deposit, which keeps the customer from being guessed. Both come with the proof.

*Block coordinates are omitted so proofs remain valid across block re-organizations.*

### End-to-End Verification

```ts
import { InletClient, verifyTransferProof } from "inlet-stellar";

const inlet = new InletClient({ apiKey: process.env.INLET_API_KEY! });

// 1. Fetch transfer details and Merkle proof from the API
const transfer = await inlet.transfers.get(transferId);
const proof = await inlet.transfers.proof(transferId);

// 2. Verify leaf computation and fold sibling proof path up to root
const isValid = await verifyTransferProof(
  { ...transfer, ...proof }, // the proof adds customerId and salt
  proof.proofPath,
  proof.merkleRoot,
);

if (!isValid) {
  throw new Error("Merkle proof verification failed!");
}

console.log("Transfer cryptographically verified against root:", proof.merkleRoot);

// 3. Confirm the root was published: call `verify` on the contract at
//    proof.anchorContract. The project README has a ready-made command.
```

---

## Amounts (uint256-Safe BigInt Helpers)

Base-unit amounts (`amount_raw`) are returned as decimal **strings** to prevent precision loss on values exceeding `Number.MAX_SAFE_INTEGER` (e.g. 18-decimal tokens).

Never use `parseFloat` or standard JS `Number` for financial amounts. Use the built-in BigInt utilities:

```ts
import { formatBaseUnits, parseToBaseUnits } from "inlet-stellar";

// Convert base units to human-readable strings (trims trailing zeros):
formatBaseUnits("25000000", 7); // "2.5" (XLM, 7 decimals)
formatBaseUnits("1500000000000000000", 18); // "1.5" (ETH/ERC20, 18 decimals)

// Parse human-readable input to base-unit decimal strings:
parseToBaseUnits("2.5", 7); // "25000000"
parseToBaseUnits("1.5", 18); // "1500000000000000000"

// Excess decimal places are rejected rather than silently truncated:
parseToBaseUnits("1.12345678", 7); // Throws Error
```

---

## Versioning Policy

This package follows [Semantic Versioning 2.0.0](https://semver.org/).

- **Major** releases are required for any breaking change to the public API surface or types.
- **Minor** releases introduce backwards-compatible features and endpoints.
- **Patch** releases resolve bugs and maintenance items.

### Compatibility Contracts

Continuous integration on both the Go backend and this SDK enforces the byte-exact webhook signature fixture and the Merkle specification fixture permanently.

See [VERSIONING.md](https://github.com/sogobanwo/inlet/blob/main/sdk/VERSIONING.md) for full details.
