# Publishing proofs and hosting

Both build on the [quick start](../README.md#run-it-locally).

## Publish proofs to your own registry

To publish proofs, deploy your own registry (Stellar CLI 30 or newer), fill in
`backend/.env.anchorer` from `.env.anchorer.example`, and start the anchorer:

```sh
cd contracts && stellar contract build
stellar contract deploy --wasm target/wasm32v1-none/release/proof_registry.wasm \
  --source <key> --network testnet -- --anchorer <key's address>
cd ../backend && docker compose --profile anchor up -d anchorer
```

For a local dashboard, also set `NEXT_PUBLIC_PROOF_REGISTRY` in
`web/apps/dashboard/.env.local` to your contract's ID. Customer receipts from any
other contract are refused.

### Upgrading from the first registry

Proofs now include the customer, which needs a new contract. The first one cannot
check them.

1. Let the old anchorer publish what it has (no batch left with status `closed`),
   then stop it.
2. Deploy the new contract and put its ID in `backend/.env.anchorer`.
3. Run the migrations and start the new anchorer.

Older proofs keep working: each one records which contract it was published to.

## Host the demo

One server with Docker, and a domain pointing at it. After the setup above, add
these to `backend/.env`:

```sh
DEMO_DOMAIN=demo.example.com
PROOF_REGISTRY=                # same as ANCHOR_CONTRACT_ID
INLET_DEMO_API_KEY=            # a sandbox key; visitors get read-only access
```

```sh
cd backend
docker compose -f docker-compose.yml -f docker-compose.demo.yml --profile anchor \
  up --build -d api ingester poller dispatcher anchorer dashboard caddy
```

Only the dashboard is public, over HTTPS. The API listens on the server itself,
and the database only inside Docker.

## Demo visitors

Setting `INLET_DEMO_API_KEY`
adds a read-only demo sign-in for visitors. All dashboard visitors reach the API
from one address, so raise the API's `RATE_LIMIT_PER_MIN` (default 100) on a
shared deployment: each open page makes roughly 20 requests a minute.
