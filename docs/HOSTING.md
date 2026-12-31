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
  up --build -d api ingester poller dispatcher anchorer marketing store console docs dashboard caddy
```

The landing page is at `/`, sign-in at `/signin`, the dashboard at `/dashboard`,
the demo shop at `/shop`, the docs at `/docs` and the staff console at `/staff`. The customer API is at
`/v1`, for the SDK. Only these are public, over HTTPS. The rest of the API listens
on the server itself, and the database only inside Docker.

## Staff console

Create the first account from the command line. It prints a password once.
The login and port are the `POSTGRES_*` values in `backend/.env`:

```sh
cd backend
DATABASE_URL='postgres://USER:PASSWORD@HOST:PORT/inletdb?sslmode=disable' \
  go run ./cmd/admin-bootstrap -email you@example.com
```

Sign in at `/staff` to add customers and give them API keys, credit unmatched
deposits and review tokens.

Signing in needs a code sent to that address, so set up email first. While
`APP_ENV=development`, the code is written to the API's log instead.

## Email

Inlet sends codes, invites, password links and alerts through
[Resend](https://resend.com). Verify your domain there, make a key that can only
send, and copy `backend/.env.api.example` to `backend/.env.api`:

| Setting | Value |
| --- | --- |
| `RESEND_API_KEY` | the key |
| `EMAIL_FROM` | an address at the verified domain |
| `SUPPORT_EMAIL` | where replies go |

Links in emails use `https://DEMO_DOMAIN`. If people reach the site at another
address, set `PUBLIC_URL` to it in `.env`.

Emails wait in the database and are retried until they expire. Resend's free plan
sends 100 a day. After that, people can't sign up or sign in on a new device until
midnight UTC, so move to a paid plan before you get close.

## Database passwords

The defaults in this repository are public. On a server, replace them:

```sh
./scripts/set-db-passwords.sh
```

It prints what to run next. Services can't reach the database until then, which
takes a few seconds.

## Backups

`scripts/backup.sh` saves the database to `~/backups` and keeps 14. With `verify`,
it also restores the copy into a scratch database and compares them. Run it every
night with `crontab -e`:

```
17 2 * * * BACKUP_REMOTE=r2:inlet-backups $HOME/inlet/scripts/backup.sh verify >> $HOME/backups/log 2>&1
```

`BACKUP_REMOTE` is any [rclone](https://rclone.org) destination. Without it, the
copies are lost if the server is. To restore one into an empty database:

```sh
docker exec -i backend-postgres-1 pg_restore -U USER -d DATABASE < backup.dump
```

A new server also needs new passwords for the service logins, as above.

## Monitoring

`GET /v1/status` answers 503 when deposits, proofs or emails have fallen behind.
`.github/workflows/uptime.yml` checks it and the main pages every 15 minutes, and
GitHub emails you when a check fails. Change the address in it to your own.

## When Stellar resets its test network

Stellar wipes testnet a few times a year, and
[announces it first](https://developers.stellar.org/docs/learn/fundamentals/networks#testnet-and-futurenet-data-reset). Businesses,
teams, API keys and wallets in Inlet are not affected. Your deposit address, the
proof registry and every past payment are, so old receipts can no longer be
checked. Deposits stop, and `/v1/status` says so, until you:

1. Take a backup and stop the ingester and anchorer.
2. Fund the deposit address with Friendbot, using the same key, and add its
   trustlines again.
3. Deploy the registry again, and set its new ID in `.env.anchorer` and
   `PROOF_REGISTRY`.
4. Move the `stellar` row of `chain_sync_status` to the new network's latest
   ledger, then start both again and rebuild the dashboard.

Tell your customers before the date. This emails every owner, and says how many
that is before you add `-send`:

```sh
DATABASE_URL='postgres://USER:PASSWORD@HOST:PORT/inletdb?sslmode=disable' \
  go run ./cmd/announce -subject "Testnet resets on March 18" -file message.txt
```

## USDC and EURC

Inlet trusts Circle's USDC and EURC for the network in `STELLAR_NETWORK`, and XLM.
Any other token waits for staff approval, and no webhook is sent for it before then.

A Stellar address can only receive a token it has a trustline to. Add trustlines
for USDC and EURC to your deposit address, or customers can't pay in them.

## The demo shop

`web/apps/store` is a small shop built on the SDK. Each order gets its own wallet
and memo, and only a signed webhook can mark it paid. Its orders use the demo
account, so they also show up in the demo dashboard.

The shop registers its webhook on the first order, at `https://DEMO_DOMAIN/shop/api/webhooks/inlet`.
If visitors use a different address, set `SHOP_PUBLIC_URL` in `backend/.env`. Orders
and the webhook secret are kept in the `store_data` volume.

To run it on your machine, build the SDK (`pnpm install && pnpm build` in `sdk/`),
copy `.env.example` to `.env.local` in `web/apps/store`, and run
`pnpm --filter @inlet/store dev` in `web/`. Then open <http://localhost:3000/shop>.
Webhooks need a public https address, so point `SHOP_PUBLIC_URL` at a tunnel.

## Demo visitors

Setting `INLET_DEMO_API_KEY`
adds a read-only demo sign-in for visitors. All dashboard visitors reach the API
from one address, so raise the API's `RATE_LIMIT_PER_MIN` (default 100) on a
shared deployment: each open page makes roughly 20 requests a minute.

## Deploy on every push

`.github/workflows/deploy.yml` deploys `main` once the Backend, Web, SDK and
Contracts checks have all passed. It signs in to the server with a key that can
only run `scripts/deploy.sh`. The script builds first, so a failed build changes
nothing, and it goes back to the previous version if the new one doesn't answer.
It does not undo database migrations.

On the server, with this repository cloned to `~/inlet`:

```sh
install -m 755 ~/inlet/scripts/deploy.sh ~/deploy.sh
ssh-keygen -t ed25519 -N '' -f deploy_key
echo "command=\"$HOME/deploy.sh\",restrict $(cat deploy_key.pub)" >> ~/.ssh/authorized_keys
```

Then add these repository secrets on GitHub and delete `deploy_key`:

| Secret | Value |
| --- | --- |
| `DEPLOY_HOST` | `user@server-address` |
| `DEPLOY_SSH_KEY` | the contents of `deploy_key` |
| `DEPLOY_KNOWN_HOSTS` | the output of `ssh-keyscan -t ed25519 server-address`, after checking it |

To deploy again by hand, run `~/deploy.sh` on the server.
