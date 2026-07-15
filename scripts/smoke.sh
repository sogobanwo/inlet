#!/usr/bin/env bash
# Schema smoke gate: apply-time verification of every [DB] requirement in the
# FRD. Requires DATABASE_URL and an already-migrated database. Expects
# EXACTLY 36 OK notices and zero FAILED/ERROR lines.
set -euo pipefail

: "${DATABASE_URL:?set DATABASE_URL, e.g. postgres://user:pass@host:5432/db?sslmode=disable}"

out="$(psql "$DATABASE_URL" -q -f db/smoke_tests.sql 2>&1 || true)"
echo "$out"

if echo "$out" | grep -Eq "FAILED|ERROR"; then
  echo "✗ schema smoke suite reported failures" >&2
  exit 1
fi

ok_count="$(echo "$out" | grep -c ' OK: ' || true)"
if [[ "$ok_count" -ne 36 ]]; then
  echo "✗ expected 36 OK checks, got $ok_count" >&2
  exit 1
fi

echo "✓ schema smoke suite: 36/36"
