<h1 align="center">Inlet</h1>

<p align="center"><strong>Deposit infrastructure for Stellar: credit every payment to the right customer, and let them prove it.</strong></p>

<p align="center">
  <a href="https://github.com/sogobanwo/inlet/actions/workflows/backend.yml"><img alt="Backend checks" src="https://github.com/sogobanwo/inlet/actions/workflows/backend.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/sogobanwo/inlet/actions/workflows/web.yml"><img alt="Web checks" src="https://github.com/sogobanwo/inlet/actions/workflows/web.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/sogobanwo/inlet/actions/workflows/contracts.yml"><img alt="Contract checks" src="https://github.com/sogobanwo/inlet/actions/workflows/contracts.yml/badge.svg?branch=main"></a>
  <a href="https://www.npmjs.com/package/inlet-stellar"><img alt="npm version" src="https://img.shields.io/npm/v/inlet-stellar"></a>
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <a href="https://inlet.thecodedcoder.xyz">Website</a> ·
  <a href="https://inlet.thecodedcoder.xyz/docs">Documentation</a> ·
  <a href="https://inlet.thecodedcoder.xyz/signup">Create an account</a> ·
  <a href="https://inlet.thecodedcoder.xyz/shop">Demo shop</a> ·
  <a href="docs/media/demo.mp4">Demo video</a>
</p>

Exchanges, wallets and shops often take deposits from many customers at one Stellar
address, where only a memo says who each payment is from. Inlet watches that
address, credits each deposit to the right customer, notifies your server, and
publishes proof to a smart contract that your customers can check for themselves.
It never holds customer funds or keys.

> [!IMPORTANT]
> Inlet runs on Stellar **testnet** and has not been audited. Do not use it with
> real funds.

## Contents

- [Features](#features)
- [Quick start](#quick-start)
- [How it works](#how-it-works)
- [Run it locally](#run-it-locally)
- [Testing](#testing)
- [Deployment](#deployment)
- [Security](#security)
- [Limitations and roadmap](#limitations-and-roadmap)
- [Contributing](#contributing)
- [License](#license)

## Features

**Deposits**

- Detects payments and path payments in XLM, USDC, EURC and any other Stellar asset.
- Credits by memo, or by the customer ID inside an `M...` address.
- Holds payments with a missing, wrong or conflicting memo for review. They are
  never dropped or guessed.
- Finds a missed payment from its transaction hash.
- Marks unknown tokens, including fakes named `USDC`, as unverified until staff
  approve them.

**Proofs**

- Batches deposits into a Merkle tree and publishes its root to a Soroban contract.
- Gives each customer a receipt link. Their browser checks it against Stellar, not
  through Inlet, and needs no account.

**Business accounts**

- Self-service sign-up, confirmed with an emailed code.
- Teams with owner, developer and viewer roles, and invites by email.
- API keys you can create and revoke, and a log of who changed what.
- A code for each new device, password reset by email, and alerts for new sign-ins,
  password changes and API key changes.

**Developers and operators**

- REST API, signed webhooks and a typed [SDK](sdk) with no dependencies.
- A staff console for unmatched deposits, token approval, customers and an audit log.
- A public status endpoint, backups that are tested by restoring them, and optional
  Prometheus metrics.

| A customer's receipt, verified | The same deposit, claimed by someone else |
| --- | --- |
| ![The contract confirms the deposit was recorded for this customer](docs/media/verified.png) | ![The contract rejects the same deposit for a different customer ID](docs/media/rejected.png) |

## Quick start

1. [Create an account](https://inlet.thecodedcoder.xyz/signup) and make a key on the
   **API keys** page.
2. Install the SDK, which needs Node 18.17 or newer:

   ```sh
   npm install inlet-stellar
   ```

3. Give a customer their own deposit details:

   ```ts
   import { InletClient } from "inlet-stellar";

   const inlet = new InletClient({ apiKey: process.env.INLET_API_KEY! });

   const wallet = await inlet.wallets.create({ label: "Ada" });
   const route = await inlet.depositRoutes.create(wallet.id);

   // Show the customer all three. Their receipt names the ID.
   console.log(route.address, route.memo, wallet.id);
   ```

4. Add your endpoint on the **Webhooks** page, and check each message's signature
   against the raw request body:

   ```ts
   import { constructEvent } from "inlet-stellar";

   // Throws if the signature is wrong or too old.
   const event = constructEvent(rawBody, signatureHeader, webhookSecret);
   ```

Next: the [full quickstart](https://inlet.thecodedcoder.xyz/docs/getting-started/quickstart),
[API reference](https://inlet.thecodedcoder.xyz/docs/api/overview),
[webhooks guide](https://inlet.thecodedcoder.xyz/docs/concepts/webhooks) and
[SDK reference](sdk/README.md).

## How it works

```mermaid
flowchart LR
    H[Stellar Horizon] --> I[Ingester]
    I --> DB[(PostgreSQL)]
    DB --> D[Dispatcher] -->|signed webhooks| W[Your server]
    DB <--> API[API] <--> U[Dashboard, staff console and SDK]
    API -->|codes, invites and alerts| E[Email]
    DB --> A[Anchorer] -->|batch roots| C{{Soroban proof registry}}
    U -.->|checks proofs directly| C
```

1. The **ingester** reads each closed ledger and saves its deposits together with its
   own position, so a crash resumes without gaps or duplicates.
2. The **dispatcher** sends signed webhooks and retries the ones that fail.
3. The **anchorer** groups deposits into a batch and publishes its root.
4. The **proof registry** recomputes a deposit's fingerprint on-chain and returns when
   it was published. Checking is a free, read-only call.

Read more about [settlement proofs](https://inlet.thecodedcoder.xyz/docs/concepts/settlement-proofs),
or [verify a real deposit from your terminal](docs/VERIFY.md). The testnet registry is
[`CCOPCYEW…5KPEDA`](https://stellar.expert/explorer/testnet/contract/CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA).

### Repository layout

| Path | Contents | Built with |
| --- | --- | --- |
| [`backend/`](backend) | API, ingester, dispatcher, anchorer and migrations | Go, PostgreSQL |
| [`contracts/`](contracts) | Proof registry | Rust, Soroban SDK |
| [`sdk/`](sdk) | `inlet-stellar` client library | TypeScript |
| [`web/`](web) | Dashboard, staff console, docs, website and demo shop | Next.js |
| [`docs/`](docs) | Hosting, verification and project history | |
| [`scripts/`](scripts) | Deployment, backups and database passwords | Bash |

## Run it locally

You need Docker, Node 20 or newer, and pnpm.

**1. Start the backend.** It uses ports 8080 and 5433.

```sh
git clone https://github.com/sogobanwo/inlet.git
cd inlet/backend
cp .env.example .env
docker compose up --build -d api ingester dispatcher
```

**2. Choose an address to watch.** Use any testnet account funded with
[Friendbot](https://lab.stellar.org/account/fund?$=network$id=testnet), in place of
`G...`. Inlet only needs its public address.

```sh
docker compose exec postgres psql -U inlet -d inletdb -c \
  "INSERT INTO monitored_accounts (chain_id, address) SELECT id, 'G...' FROM chains WHERE name = 'stellar'"
```

**3. Start the dashboard.**

```sh
cd ../web
pnpm install
cp apps/dashboard/.env.example apps/dashboard/.env.local
pnpm dev:dashboard
```

**4. Create an account** at <http://localhost:3000/signup>. No email is sent locally, so
read your code from the log, in `backend/`:

```sh
docker compose logs api | grep "Inlet code"
```

**5. Make a deposit.** Create a wallet and a deposit route, then send testnet XLM to the
address and memo shown. It appears on the **Transfers** page, usually within 15 seconds.

Publishing proofs needs your own copy of the contract. See
[Publish proofs to your own registry](docs/HOSTING.md#publish-proofs-to-your-own-registry).

### Configuration

Each file has a commented example beside it. Files with real values are ignored by Git.

| File | Settings |
| --- | --- |
| `backend/.env` | Ports, database login, Stellar network and Horizon servers |
| `backend/.env.api` | Optional. Email: `RESEND_API_KEY`, `EMAIL_FROM`, `SUPPORT_EMAIL` |
| `backend/.env.anchorer` | Optional. Proofs: `ANCHOR_SECRET_KEY`, `ANCHOR_CONTRACT_ID` |
| `web/apps/dashboard/.env.local` | API address and proof registry |
| `web/apps/store/.env.local` | Optional. API key and address for the demo shop |

## Testing

```sh
(cd backend && go test ./...)
(cd backend && make test-integration)   # needs Docker and backend/.env
(cd contracts && cargo test)
(cd sdk && pnpm install && pnpm build && pnpm test)
(cd web && pnpm install && pnpm lint)
```

GitHub Actions runs these on every push to `main` and every pull request.

## Deployment

The hosted service deploys from `main` after every check passes, and goes back to the
previous version if the new one doesn't start. The [hosting guide](docs/HOSTING.md)
covers running your own, including email, database passwords, backups, monitoring and
Stellar testnet resets.

`GET /v1/status` needs no key and answers `503` when deposits, proofs or emails fall
behind: [current status](https://inlet.thecodedcoder.xyz/v1/status).

## Security

- Passwords are stored as bcrypt hashes. API keys, sessions and sign-in codes are
  stored as SHA-256 hashes.
- Each service has its own database login, limited to what it needs.
- Published proofs contain only a salted fingerprint, never a customer's identity.
- A payment sent before its memo was assigned goes to review, so nobody can claim it by
  getting that memo later.
- The receipt page accepts proofs only from known contracts.

Found a vulnerability? Please don't post the details publicly. Open an
[issue](https://github.com/sogobanwo/inlet/issues) that only asks for a private contact.

## Limitations and roadmap

- Soroban token transfers, account merges and account creations are not detected yet.
- A receipt proves what Inlet recorded, not that a company updated its own balances.
- Proofs name an asset by Inlet's internal ID, not by its code and issuer.
- When Stellar resets testnet, accounts and API keys stay, but older receipts can no
  longer be checked.

Planned:

1. Give customers `M...` addresses, so there is no separate memo to forget.
2. Detect Soroban token transfers.
3. Name assets in proofs by code and issuer.
4. Complete a security audit, then launch on mainnet.

## Contributing

Issues and pull requests are welcome. For a larger change, please open an issue first.
Add tests for changed behaviour, and run the checks above before you open a pull request.

See the [project history](docs/HISTORY.md) for what was built when.

## License

[MIT](LICENSE)
