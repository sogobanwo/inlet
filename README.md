# Inlet

**Crypto deposits that customers can check for themselves, on Stellar.**

Inlet detects deposits for exchanges, wallets and payment companies, credits
each one to the right customer, and publishes proof of both to a Soroban smart
contract. Customers get a receipt link and check it against Stellar themselves,
with no account.

**[Try the live demo](https://inlet.thecodedcoder.xyz)** (choose *Explore the demo*, no account needed) ·
[Create a free account](https://inlet.thecodedcoder.xyz/signup) to get your own API key ·
[Buy from the demo shop](https://inlet.thecodedcoder.xyz/shop) with test money ·
[Watch the demo (2.2 min)](docs/media/demo.mp4) ·
[Watch the pitch (1.7 min)](docs/media/pitch.mp4) ·
[See the live contract](https://stellar.expert/explorer/testnet/contract/CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA) ·
[Verify a deposit yourself](#verify-a-deposit-yourself) ·
[How to run](#how-to-run)

| Ada's receipt is verified | The same deposit, claimed by someone else, is rejected |
| --- | --- |
| ![The contract confirms the deposit was recorded for this customer](docs/media/verified.png) | ![The contract rejects the same deposit for a different customer ID](docs/media/rejected.png) |

## The problem

On Stellar, many customers of one exchange often share a single address. Only a
memo, a short tag on the payment, says who each deposit is for.

- **Get the memo wrong and the money is stranded.** It arrives with no name on
  it, and someone has to trace it by hand.
- **Get it right and you still have to trust the company.** The record of your
  deposit sits in a private database you can't check.

## Who it's for

- **Exchanges, wallets, payment companies and shops** that take deposits from
  many customers at one Stellar address.
- **Their customers**, who get a receipt they can check without trusting anyone.
- **Developers**, who add it with a small TypeScript SDK and a signed webhook.

## What Inlet does

1. **Detects** every payment to the shared address.
2. **Credits** it to the right customer by memo. Payments with a missing or
   wrong memo are recorded and held for review, never dropped or guessed.
3. **Notifies** the company's server with a signed webhook.
4. **Proves** it. Each deposit, and the customer it was credited to, goes into a
   batch. The batch's fingerprint (a Merkle root) is published to a Soroban
   contract. The customer gets a receipt link to check.
5. **Recovers** what was missed. Paste a transaction hash and Inlet finds the
   payment on Stellar, even if it was sent before the address was watched.

Inlet never holds customer funds or keys.

## How it works

```mermaid
flowchart LR
    H[Stellar Horizon] --> I[Ingester]
    I --> DB[(PostgreSQL)]
    DB --> D[Dispatcher] --> W[Company's server]
    DB <--> API[API] <--> U[Dashboard and SDK]
    DB --> A[Anchorer] -->|publishes batch root| C{{Soroban proof registry}}
    U -.->|verifies directly, not through Inlet| C
```

| Part | Built with |
| --- | --- |
| [`contracts/`](contracts) | Rust, Soroban SDK: the proof registry |
| [`backend/`](backend) | Go, PostgreSQL: detection, crediting, webhooks, batching |
| [`sdk/`](sdk) | TypeScript: API client, webhook and proof verification |
| [`web/`](web) | Next.js: dashboard, docs, marketing site, staff console |

### Why Stellar

- **The contract does the checking.** `verify` takes a deposit and its proof,
  recomputes the fingerprint on-chain and returns when it was published.
  Checking is a free, read-only call.
- **Ledgers are final when they close**, so a deposit can be credited at once,
  with no risk of it being reversed by a reorganization.
- **Memos are built in.** Shared addresses are normal on Stellar, which makes
  crediting the right customer a real problem worth solving here.

### Details that protect money

- **Nothing is skipped.** Deposits and the ingester's position are saved
  together, so a crash resumes exactly where it stopped, without duplicates.
- **Old payments can't be claimed.** A payment sent before its memo was assigned
  goes to review, so nobody can claim a stranger's deposit by getting its memo
  later.
- **Customers stay private.** Only the fingerprint is public. Each deposit is
  hashed with its own random value, so nobody can work out who was credited.
- **Forged receipts are refused.** The receipt page only trusts one known
  contract, so a fake one that approves everything gets nowhere.
- **Conflicts are never guessed.** A Stellar `M...` address has a customer ID
  inside it. If the memo names someone else, the deposit goes to review.
- **Proofs can't be forged from tree internals.** The contract takes the whole
  deposit, never a bare hash.

## On Stellar testnet

| What | Where to check it |
| --- | --- |
| Proof registry contract | [`CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA`](https://stellar.expert/explorer/testnet/contract/CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA) |
| A shop customer paid 8 USDC | [`26c542b35a7d12caf38ba21b98031aa6418571497cdb848382c2ff2a0ac9786b`](https://stellar.expert/explorer/testnet/tx/26c542b35a7d12caf38ba21b98031aa6418571497cdb848382c2ff2a0ac9786b) |
| Inlet published the proof of that payment | [`86a17e2322931ecb64aa6ce02c28efc303fe4b912f5e947bc17011abe582a2ef`](https://stellar.expert/explorer/testnet/tx/86a17e2322931ecb64aa6ce02c28efc303fe4b912f5e947bc17011abe582a2ef) |
| A shop order received 0.001 EURC | [`d9d008cbd6db9d7c25747f6b51841368c94b8bc14483468504cef17aa9f3842b`](https://stellar.expert/explorer/testnet/tx/d9d008cbd6db9d7c25747f6b51841368c94b8bc14483468504cef17aa9f3842b) |

The demo video shows the USDC payment being made, credited and verified.

## Verify a deposit yourself

This asks the contract on Stellar testnet directly. Nothing goes through Inlet,
and you don't need an account, only the
[Stellar CLI](https://developers.stellar.org/docs/tools/cli).

```sh
stellar contract invoke --network testnet --send no \
  --source-account GBE75VDG7LD7LK6TCNUTEBOO4DRT2EFSSDY3BUIGR3ENTZ335SHZHJFT \
  --id CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA \
  -- verify --root c6e3cade2454ce675011bccf16b8f47a6149854846fdf3f748942621d2780af2 \
  --transfer '{
  "chain": "stellar",
  "tx_hash": "0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39",
  "event_index": 0,
  "from_address": "GBE75VDG7LD7LK6TCNUTEBOO4DRT2EFSSDY3BUIGR3ENTZ335SHZHJFT",
  "to_address": "GDJDVXFPSGO5UAHYOCTTYGE6WRVJEQXUNMMU2SZEIUXNMVEIWI6A4ERW",
  "amount_raw": "25000000",
  "asset_id": "6e5d3ff7-283a-4edb-945a-06da55f7c140",
  "customer_id": "2a2629b7-9f92-4675-b608-f660419bb6de",
  "salt": "c5693a77641885ea04a77cdb9d90e217"
}' \
  --proof '[
  {"hash": "0b67bf8a2612b2f68551ec3519db46505d2186cc11712ba86f0fdd1be82a3c6e", "left": true}
]'
```

It returns when the batch was published:

```json
{"ledger":6485260,"timestamp":1798449961,"tx_count":2}
```

Now try to cheat. Change one digit of `customer_id` to claim the deposit for
someone else, or change `amount_raw`. Either way it returns `null`.

You can also look up [the deposit](https://stellar.expert/explorer/testnet/tx/0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39)
and [the transaction that published its batch](https://stellar.expert/explorer/testnet/tx/9487b6ce9e2b08901bbb1029b89dd3125d059af029c33160e0689c3ca3723452).

## Use it in an app

The SDK is [`inlet-stellar`](https://www.npmjs.com/package/inlet-stellar) on npm. Its code is in [`sdk/`](sdk).

```sh
npm install inlet-stellar
```

```ts
import { InletClient } from "inlet-stellar";

const inlet = new InletClient({ apiKey, baseUrl: "http://localhost:8080" });

// Give a customer an address and a memo of their own
const wallet = await inlet.wallets.create({ label: "Ada" });
const route = await inlet.depositRoutes.create(wallet.id);
console.log(route.address, route.memo, wallet.id); // show her all three

// See what they sent, and get its proof once its batch is published
const { items } = await inlet.transfers.list({ walletId: wallet.id });
const proof = await inlet.transfers.proof(items[0].id);

// Recover a payment that never showed up
await inlet.deposits.find(txHash);
```

## How to run

**The quickest way is the [live demo](https://inlet.thecodedcoder.xyz)**, which
needs no setup. To run your own copy, you need Docker, Node 20+ and pnpm.

**1. Start the backend:**

```sh
git clone https://github.com/sogobanwo/inlet.git
cd inlet/backend
cp .env.example .env
docker compose up --build -d api ingester dispatcher
```

It uses ports 8080 and 5433. If one is taken, change `HTTP_PORT` or
`POSTGRES_PORT` in `.env`.

**2. Choose a testnet address to watch.** Create one and fund it with
[Friendbot](https://lab.stellar.org/account/fund?$=network$id=testnet), or use any
funded testnet account. Inlet only needs its public address, in place of `G...`:

```sh
docker compose exec postgres psql -U inlet -d inletdb -c \
  "INSERT INTO monitored_accounts (chain_id, address) SELECT id, 'G...' FROM chains WHERE name = 'stellar'"
```

**3. Start the dashboard**, then create an account at <http://localhost:3000/signup>:

```sh
cd ../web && pnpm install
cp apps/dashboard/.env.example apps/dashboard/.env.local
pnpm --filter @inlet/dashboard dev
```

To use the SDK, make a key on the **API keys** page. Invite colleagues on the **Team**
page, as an owner, a developer or a viewer.

**4. Make a deposit.** Create a wallet and a deposit route, then send testnet XLM
from a second account to the address and memo shown. It appears on the Transfers
page by itself, usually within 15 seconds.

### Environment variables

The example files work as they are for the steps above. None of them contain
secrets.

| File | What you might change |
| --- | --- |
| `backend/.env` | `HTTP_PORT`, `POSTGRES_PORT`, the `POSTGRES_*` login, `STELLAR_HORIZON_URLS` |
| `web/apps/dashboard/.env.local` | `INLET_API_URL` if you changed `HTTP_PORT`, `NEXT_PUBLIC_PROOF_REGISTRY` for your own contract |
| `backend/.env.anchorer` | Only for publishing proofs: `ANCHOR_SECRET_KEY` (a testnet account that pays fees; keep it private) and `ANCHOR_CONTRACT_ID` |
| `web/apps/store/.env.local` | Only for the demo shop: `INLET_API_KEY`, `INLET_API_URL`, `SHOP_PUBLIC_URL` |

These steps don't publish proofs, because that needs your own contract. To set that up, or host the demo on a server, see
[Publishing proofs and hosting](docs/HOSTING.md).

## Tests

```sh
(cd contracts && cargo test)
(cd backend && go test ./...)
(cd backend && make test-integration)   # needs Docker and backend/.env
(cd sdk && pnpm install && pnpm test)
```

These cover altered deposits, deposits claimed for the wrong customer, unauthorized publishing, crash recovery, wrong
memos and keeping customers' data separate.

## Status and what's next

Inlet runs on Stellar **testnet**. It has not been audited, and is not ready for
real funds.

Nothing in the live demo is mocked: its payments, webhooks and proofs are real, and
use test money.

Known limits:

- Payments and path payments are detected. Soroban token transfers, account
  merges and account creations are not yet.
- A receipt proves what Inlet recorded: this deposit, for this customer ID. It
  can't prove the company added the money to its own internal balance, and
  customers need to know their ID before paying for it to mean much.
- Inlet doesn't send emails yet. Sign-up doesn't confirm that an email address is
  yours, and invites and new-password links are copied and sent by hand.
- The pitch video was recorded before proofs included the customer.
- A proof names its asset by Inlet's internal ID, not its Stellar asset code.
- XLM, and Circle's USDC and EURC, are trusted from the start. Staff approve any
  other token before customers hear about deposits in it.

Next:

1. Give customers `M...` addresses, so there is no separate memo to forget.
2. Detect Soroban token transfers.
3. Name assets in proofs by code and issuer.
4. Get a security review, then launch on mainnet.

## What was built when

This repository combines three earlier ones (`inlet`, `inlet-sdk` and
`inlet-web`) with their full history. Everything up to the three import commits
on December 24, 2026 existed before.

Built since then: the Soroban proof registry and the service that publishes to
it, live payment detection from Stellar ledgers, the dashboard's real data and
in-browser verification, the deposit finder, customer receipts, USDC and EURC
support, business accounts with teams and API keys, the working staff console, the demo shop, and the published SDK. The
[commit history](https://github.com/sogobanwo/inlet/commits/main) shows each step.

## License

[MIT](LICENSE)
