# Migration Policy (FOUND-5)

## 1. Forward-Only Architecture

Rollbacks (`migrate:down` blocks) are strictly forbidden in production pipelines. All schema modifications must be introduced as cumulative, forward-moving changes via new migration files to ensure deterministic deployments and prevent data loss.

## 2. Sequential Numbering

Migrations must follow a strict forward-only 6-digit prefix sequencing layout (e.g., `000001_baseline.up.sql`, `000002_add_indexes.up.sql`) managed within the `./migrations` directory.

## 3. Mandatory Smoke Gate

Every pull request introducing a schema migration must pass a local orchestration deployment verification layer (`docker compose up --build` exiting successfully with a completely clean schema dump to `./db/schema.sql`) before being permitted to merge into the `main` branch.
