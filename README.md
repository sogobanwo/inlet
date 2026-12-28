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

## Live on Stellar testnet

| | |
| --- | --- |
| Proof registry contract | [`CDLPQ4B7VADAXWRUK4WHNJUWQPSBDD73M7U2IBMHVSBGEWHV44NVPOR6`](https://stellar.expert/explorer/testnet/contract/CDLPQ4B7VADAXWRUK4WHNJUWQPSBDD73M7U2IBMHVSBGEWHV44NVPOR6) |
| A deposit Inlet detected | [`0b34028e…`](https://stellar.expert/explorer/testnet/tx/0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39) |
| The transaction publishing its batch | [`1836229a…`](https://stellar.expert/explorer/testnet/tx/1836229a69c86f813c7800577cf4eada48e17e6b223cad8c6841d2419dba9418) |

Check that deposit yourself with Stellar CLI 30 or newer. This asks the contract
directly; nothing goes through Inlet:

```sh
stellar keys generate visitor --network testnet --fund
stellar contract invoke --network testnet --source visitor --send no \
  --id CDLPQ4B7VADAXWRUK4WHNJUWQPSBDD73M7U2IBMHVSBGEWHV44NVPOR6 \
  -- verify --root c67f7f4f4e3ef260d884a53e33b8640c6c1bf17095f32059a420d636cf4707b4 \
  --transfer '{
  "chain": "stellar",
  "tx_hash": "0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39",
  "event_index": 0,
  "from_address": "GBE75VDG7LD7LK6TCNUTEBOO4DRT2EFSSDY3BUIGR3ENTZ335SHZHJFT",
  "to_address": "GDJDVXFPSGO5UAHYOCTTYGE6WRVJEQXUNMMU2SZEIUXNMVEIWI6A4ERW",
  "amount_raw": "25000000",
  "asset_id": "74d5929d-efc8-4b9d-bd68-76f6a15bc3d5"
}' \
  --proof '[
  {
    "hash": "da77bbd9847e9f1fc5ea1a24627d34f00d28ea4621004459c411a4efef2ca570",
    "left": false
  },
  {
    "hash": "56ed3d7dda27bd280699a97e8faf70077b6d9b41ebe896fe36b2cbc3e2d127f4",
    "left": false
  },
  {
    "hash": "1defcf05af2a1e0e6e77fdd7bccaffe2659c82e3cdbb902ce1621696fd2df608",
    "left": false
  }
]'
```

It returns when the batch was published. Change any value, such as the amount,
and it returns `null`.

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

If a payment never appears, for example because it was sent before the address
was watched, look it up by transaction hash. Inlet records it, and credits it if
its memo's route existed when it was sent; otherwise staff review it:

```sh
curl -X POST localhost:8080/v1/deposits/find -H "Authorization: Bearer $KEY" \
  -H 'Content-Type: application/json' -d '{"chain":"stellar","tx_hash":"..."}'
```

To see it in the dashboard, set `INLET_API_URL`, start it, and sign in with your
API key:

```sh
cd web && pnpm install
cp apps/dashboard/.env.example apps/dashboard/.env.local
pnpm --filter @inlet/dashboard dev   # http://localhost:3000
```

Opening a deposit shows **Verify on Stellar**. That check runs in your browser
and calls the public contract directly, not Inlet. Setting `INLET_DEMO_API_KEY`
adds a read-only demo sign-in for visitors. All dashboard visitors reach the API
from one address, so raise the API's `RATE_LIMIT_PER_MIN` (default 100) on a
shared deployment: each open page makes roughly 20 requests a minute.

To publish proofs, deploy your own registry (Stellar CLI 30 or newer), fill in
`backend/.env.anchorer` from `.env.anchorer.example`, and start the anchorer:

```sh
cd contracts && stellar contract build
stellar contract deploy --wasm target/wasm32v1-none/release/proof_registry.wasm \
  --source <key> --network testnet -- --anchorer <key's address>
cd ../backend && docker compose --profile anchor up -d anchorer
```

## Host the demo

One server with Docker, and a domain pointing at it. After the setup above, add
these to `backend/.env`:

```sh
DEMO_DOMAIN=demo.example.com
INLET_DEMO_API_KEY=            # a sandbox key; visitors get read-only access
```

```sh
cd backend
docker compose -f docker-compose.yml -f docker-compose.demo.yml --profile anchor \
  up --build -d api ingester poller dispatcher anchorer dashboard caddy
```

Only the dashboard is public, over HTTPS. The API listens on the server itself,
and the database only inside Docker.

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
- The staff console shows sample data. The dashboard shows real data.

## Provenance

This repository combines three earlier repositories (`inlet`, `inlet-sdk`,
`inlet-web`) with their full commit history. Everything up to the three import
commits predates this repository; the git log shows what was built afterwards.

## License

[MIT](LICENSE)
