# Inlet Stellar

Stellar deposit detection, customer attribution, signed webhooks and verifiable
settlement proofs.

An exchange or wallet shares one Stellar address between customers and tells them
apart by memo. Inlet watches that address, credits each deposit to the right
customer, holds deposits with a missing or wrong memo for review, and notifies
the customer's server. It then publishes a fingerprint of every batch of
deposits to a Soroban contract, so anyone can check a deposit without trusting
Inlet.

```text
Horizon ─► ingester ─► PostgreSQL ─► dispatcher ─► customer webhook
                          │   ▲
                          │   └──── api ◄── SDK
                          ▼
                       anchorer ─► proof-registry contract ◄─ verify (anyone)
```

The service never holds customer keys. The anchorer has one key of its own,
which only pays fees and publishes fingerprints.

| Directory | Contents |
| --- | --- |
| `backend/` | Go services and PostgreSQL schema |
| `contracts/` | Soroban proof registry |
| `sdk/` | TypeScript SDK |
| `web/` | Marketing site, dashboard, staff console and docs |

<!-- testnet -->

## Run it

Needs Docker and Node 20+ with pnpm. In `backend/`:

```sh
cp .env.example .env
docker compose up --build -d api ingester dispatcher
./scripts/seed-sdk-test-key.sh          # prints an API key
```

Tell Inlet which testnet address to watch. Any funded testnet account works; it
only needs the public address:

```sh
docker compose exec postgres psql -U inlet -d inletdb -c \
  "INSERT INTO monitored_accounts (chain_id, address) SELECT id, 'G...' FROM chains WHERE name = 'stellar'"
```

Create a wallet and a deposit route, then send testnet XLM to the address and
memo it returns:

```sh
curl -X POST localhost:8080/v1/wallets -H "Authorization: Bearer $KEY"
curl -X POST localhost:8080/v1/wallets/$WALLET_ID/deposit-routes \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{"chain":"stellar"}'
curl localhost:8080/v1/transfers -H "Authorization: Bearer $KEY"
```

To publish proofs, deploy your own registry (Stellar CLI 30 or newer), fill in
`backend/.env.anchorer` from `.env.anchorer.example`, and start the anchorer:

```sh
cd contracts && stellar contract build
stellar contract deploy --wasm target/wasm32v1-none/release/proof_registry.wasm \
  --source <key> --network testnet -- --anchorer <key's address>
cd ../backend && docker compose --profile anchor up -d anchorer
```

## Test it

```sh
(cd backend && go test ./...)
(cd contracts && cargo test)
(cd sdk && pnpm install && pnpm test)
```

## Limits

- Stellar payments and path payments are recorded. Contract (Soroban token)
  transfers, account merges and account creations are not yet.
- A proof names its asset by Inlet's internal ID, not the Stellar asset code.
- The dashboard and staff console show sample data.

## Provenance

This repository combines three earlier repositories (`inlet`, `inlet-sdk`,
`inlet-web`) with their full commit history. Everything up to the three import
commits predates this repository; the git log shows what was built afterwards.
