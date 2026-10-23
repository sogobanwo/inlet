#!/usr/bin/env bash
# ADM-5 live check: customer list/detail and audited KYC changes through the
# real API and database. Every step prints PASS/FAIL; the run is logged to
# scripts/out/ so the evidence can be attached to issue #26.
#
# Usage (rebuild first so the api container has the new handlers):
#   docker compose up --build -d api
#   ADMIN_EMAIL=you@example.com ./scripts/adm5-live-check.sh
#
# Optional role check (a read_only staff account must be able to view but not change):
#   RO_EMAIL=readonly@example.com ADMIN_EMAIL=... ./scripts/adm5-live-check.sh
#   (create that account once as a superadmin via POST /admin/staff with role
#    read_only; its password is shown once. Deactivate it afterwards.)
#
# Passwords are prompted (hidden) unless ADMIN_PASSWORD / RO_PASSWORD are set.
# The script creates one throwaway customer and deletes it at the end; its
# audit rows stay, because the audit log is append-only.
#
# Requires: curl, jq, docker compose (run from the backend repo root).

set -u

BASE="${BASE:-http://localhost:8080}"
OUT_DIR="scripts/out"
mkdir -p "$OUT_DIR"
LOG="$OUT_DIR/adm5-live-check-$(date -u +%Y%m%dT%H%M%SZ).log"
exec > >(tee "$LOG") 2>&1

PASS=0
FAIL=0
TOKEN=""
CID=""

for bin in curl jq docker; do
  command -v "$bin" >/dev/null 2>&1 || {
    echo "missing dependency: $bin"
    exit 2
  }
done

ok() {
  PASS=$((PASS + 1))
  echo "  PASS: $1"
}
bad() {
  FAIL=$((FAIL + 1))
  echo "  FAIL: $1"
}
step() {
  echo
  echo "== $1"
}

psql_run() { docker compose exec -T postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -v ON_ERROR_STOP=1'; }

login() { # login <email> <password> -> prints the token
  jq -n --arg e "$1" --arg p "$2" '{email:$e,password:$p}' |
    curl -s -X POST "$BASE/admin/login" -H 'Content-Type: application/json' -d @- |
    jq -r '.token // .session_token // .access_token // empty'
}

get() { curl -s -w '\n%{http_code}' "$BASE$1" -H "Authorization: Bearer $TOKEN"; }

post_code() { # post_code <path> <json> -> prints the HTTP status
  curl -s -o /tmp/adm5.body -w '%{http_code}' -X POST "$BASE$1" \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$2"
}

kyc_of() { get "/admin/customers/$CID" | sed '$d' | jq -r '.kyc_status // empty'; }

cleanup() {
  if [ -n "$CID" ]; then
    echo
    echo "== cleanup: deleting the throwaway customer"
    echo "DELETE FROM users WHERE id = '$CID';" | psql_run >/dev/null 2>&1
  fi
}
trap cleanup EXIT

summary() {
  echo
  echo "== summary: $PASS passed, $FAIL failed"
  echo "log: $LOG"
  [ "$FAIL" -eq 0 ]
}

# ---------------------------------------------------------------- 1. login
step "1. login as the operator"
: "${ADMIN_EMAIL:?set ADMIN_EMAIL}"
if [ -z "${ADMIN_PASSWORD:-}" ]; then
  read -rsp "password for $ADMIN_EMAIL: " ADMIN_PASSWORD
  echo
fi
TOKEN=$(login "$ADMIN_EMAIL" "$ADMIN_PASSWORD")
unset ADMIN_PASSWORD
if [ -n "$TOKEN" ]; then ok "logged in (token ${TOKEN:0:6}...)"; else
  bad "login failed"
  summary
  exit 1
fi
OPS_TOKEN="$TOKEN"

# ---------------------------------------------------------------- 2. fixture
step "2. create a throwaway customer (status pending)"
EMAIL="adm5-live-$(date +%s)@example.com"
CID=$(echo "INSERT INTO users (email) VALUES ('$EMAIL') RETURNING id;" | psql_run | head -1)
if [ -n "$CID" ]; then ok "customer $CID"; else
  bad "could not insert the customer"
  summary
  exit 1
fi

# ---------------------------------------------------------------- 3. reads
step "3. list and detail"
found=$(get "/admin/customers?kyc_status=pending&limit=200" | sed '$d' | jq -r --arg id "$CID" 'map(select(.id == $id)) | length')
[ "$found" = "1" ] && ok "customer appears in the pending list" || bad "customer not found in the pending list (found=$found)"
detail=$(get "/admin/customers/$CID" | sed '$d')
echo "$detail" | jq .
[ "$(echo "$detail" | jq -r '.kyc_status')" = "pending" ] && ok "detail shows pending" || bad "detail does not show pending"
[ "$(echo "$detail" | jq -r '.wallet_count')" = "0" ] && ok "wallet_count is 0" || bad "unexpected wallet_count"
code=$(get "/admin/customers?kyc_status=approved" | tail -1)
[ "$code" = "400" ] && ok "list with an invalid kyc_status filter -> 400" || bad "invalid filter -> $code"

# ---------------------------------------------------------------- 4. change
step "4. verify the customer (pending -> verified)"
code=$(post_code "/admin/customers/$CID/kyc-status" '{"status":"verified","note":"adm5 live check"}')
[ "$code" = "204" ] && ok "set verified -> 204" || bad "set verified -> $code: $(cat /tmp/adm5.body)"
[ "$(kyc_of)" = "verified" ] && ok "detail now shows verified" || bad "detail does not show verified"

# ---------------------------------------------------------------- 5. rejections
step "5. everything that must be refused, and must not be audited"
code=$(post_code "/admin/customers/$CID/kyc-status" '{"status":"verified"}')
[ "$code" = "409" ] && ok "same status again -> 409" || bad "same status again -> $code"
for body in '{"status":"approved"}' '{"status":"Verified"}' '{"status":" verified"}' '{"status":""}' '{}'; do
  code=$(post_code "/admin/customers/$CID/kyc-status" "$body")
  [ "$code" = "400" ] && ok "$body -> 400" || bad "$body -> $code"
done
for id in 00000000-0000-0000-0000-000000000000 nope; do
  code=$(post_code "/admin/customers/$id/kyc-status" '{"status":"verified"}')
  [ "$code" = "404" ] && ok "unknown id '$id' -> 404" || bad "unknown id '$id' -> $code"
done
[ "$(kyc_of)" = "verified" ] && ok "status still verified after the refused calls" || bad "status changed by a refused call"

# ---------------------------------------------------------------- 6. audit
step "6. audit: exactly one row, with before/after and the note"
rows=$(echo "SELECT detail FROM admin_audit_log WHERE action = 'user.kyc_update' AND entity_id = '$CID';" | psql_run)
echo "$rows" | jq . 2>/dev/null
n=$(echo "$rows" | grep -c .)
[ "$n" = "1" ] && ok "one audit row (the refused calls wrote nothing)" || bad "expected 1 audit row, found $n"
echo "$rows" | head -1 | jq -e '.before.kyc_status == "pending" and .after.kyc_status == "verified" and .note == "adm5 live check"' >/dev/null 2>&1 &&
  ok "diff is pending -> verified with the note" || bad "audit detail is not the expected diff"

# ---------------------------------------------------------------- 7. db check
step "7. the database itself refuses an out-of-vocabulary value"
err=$(echo "UPDATE users SET kyc_status = 'approved' WHERE id = '$CID';" | psql_run 2>&1)
echo "$err" | grep -qi "check constraint" && ok "CHECK constraint rejected a direct write" || bad "direct write was not rejected: $err"
[ "$(kyc_of)" = "verified" ] && ok "status untouched" || bad "status changed by the direct write"

# ---------------------------------------------------------------- 8. roles
step "8. role gating (read_only may view but not change)"
if [ -n "${RO_EMAIL:-}" ]; then
  if [ -z "${RO_PASSWORD:-}" ]; then
    read -rsp "password for $RO_EMAIL: " RO_PASSWORD
    echo
  fi
  TOKEN=$(login "$RO_EMAIL" "$RO_PASSWORD")
  unset RO_PASSWORD
  if [ -z "$TOKEN" ]; then
    bad "read_only login failed"
  else
    code=$(get "/admin/customers?limit=1" | tail -1)
    [ "$code" = "200" ] && ok "read_only can list customers" || bad "read_only list -> $code"
    code=$(post_code "/admin/customers/$CID/kyc-status" '{"status":"rejected"}')
    [ "$code" = "403" ] && ok "read_only cannot change KYC -> 403" || bad "read_only change -> $code"
    TOKEN="$OPS_TOKEN"
    [ "$(kyc_of)" = "verified" ] && ok "status unchanged by the forbidden call" || bad "forbidden call changed the status"
  fi
else
  echo "  SKIPPED: set RO_EMAIL to check the read_only role"
fi

summary
