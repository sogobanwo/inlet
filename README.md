# Inlet Chain-Agnostic Wallet Service Provider

Deposit detection, memo-based customer attribution, reconciliation, Merkle
settlement proofs, and webhooks across chains. The database schema
(`migrations/000001_baseline.up.sql`, v3.1) is the source of truth; its 36-check
verification suite lives in `db/smoke_tests.sql` and gates CI.

Design documents: `docs/` (drop in `PRD.md`, `FRD.md`, `IMPLEMENTATION.md`,
`erd_v3.dbml` from the design phase requirement IDs in code comments refer
to the FRD).

## Layout (after github.com/JoshdfG/go-production-starter)

```
cmd/api, cmd/ingester, cmd/dispatcher   three stateless binaries (starter: cmd/app)
config/                                 env-tag config structs (starter: cleanenv)
internal/app/                           wiring, graceful shutdown, migrate runner
internal/controller/http/               router + middleware (request id, rate
                                        limit, api-key auth, admin audit)
internal/entity/                        domain types mirroring the schema
internal/usecase/                       route resolution (FR-ING-3), webhook
                                        backoff + HMAC (FR-WHK-4), unit tests
internal/repo/                          lib/pq queries + memory repo + logging
                                        decorator; sqlc/query.sql ready for sqlc
internal/adapters/                      ChainAdapter interface + stellar stub
pkg/logger/                             slog constructor
migrations/                             000001_baseline.{up,down}.sql (schema v3.1)
db/smoke_tests.sql                      36 executable schema checks
scripts/smoke.sh                        the CI gate (expects exactly 36 OK)
sdk/typescript/                         zero-dependency TS SDK: API client,
                                        webhook signature + Merkle proof
                                        verification, BigInt amount helpers
```

## TypeScript SDK

`inlet-sdk` ships the integrator-facing client [inlet-sdk](`https://github.com/jes-labs/inlet-sdk`) . Its tests
carry cross-implementation fixtures: the webhook signature vector was produced
by the Go implementation and the Merkle fixture by an independent Python
implementation of the §7 spec if either language drifts, the suite fails.
`make sdk-test` runs it.

## Deviations from the starter, and why

| Starter                  | Here                                                                                            | Reason                                                                                                                                                  |
| ------------------------ | ----------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| gin                      | stdlib `net/http` ServeMux (Go 1.22 patterns)                                                   | smaller dependency surface; swap gin back freely                                                                                                        |
| cleanenv                 | 40-line reflect env-tag loader (same tag style)                                                 | keeps the ergonomics without transitive deps                                                                                                            |
| zerolog                  | `log/slog`                                                                                      | stdlib structured logging                                                                                                                               |
| golang-migrate (library) | embedded ordered-`.up.sql` runner                                                               | schema is hand-written SQL; CLI targets kept in Makefile                                                                                                |
| redis cache              | none                                                                                            | queues (webhooks, reconciliation) are Postgres-backed by design                                                                                         |
| JWT auth                 | API-key hash middleware                                                                         | FR-TEN-2: keys stored as SHA-256 only                                                                                                                   |
| swagger                  | none for now                                                                                    | add back with swag if desired                                                                                                                           |
| n/a (new)                | admin session auth: bcrypt + SHA-256 session-token hash, mirroring the existing API-key pattern | FR-ADM-1: staff auth is a separate surface from customer API keys; reuses this project's own show-once/hash-only convention rather than introducing JWT |

Sole external Go dependencies: `github.com/lib/pq`, `golang.org/x/crypto` (bcrypt for admin password hashing see ING-8).

## Quickstart

```
cp .env.example .env          # set POSTGRES_* values
make compose-up               # postgres + services
make smoke                    # apply baseline is automatic on api start;
                              # gate: 36/36 schema checks must pass
make test                     # unit tests (route precedence, webhook signing)
```
