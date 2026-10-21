#!/usr/bin/env bash
# ADM-4 live check: halt / resume a chain through the real API and verify the
# ingester obeys it. Every step prints PASS/FAIL and the whole run is written to
# a timestamped log so the evidence can be pasted into issue #25.
#
# Usage:
#   ADMIN_EMAIL=ops@inlet.example ./scripts/adm4-live-check.sh
#   (password is read from ADMIN_PASSWORD or prompted; it is never echoed)
#
# Optional env: BASE (default http://localhost:8080), CHAIN_NAME (default stellar),
#   SETTLE (6s), WAIT_HALT (20s), WAIT_RESUME (15s)
#
# ASSUMPTIONS to verify against Swagger if step 1 fails:
#   - POST /admin/login takes {"email","password"}
#   - the response holds the session token in .token (also tries .session_token, .access_token)
#   - authenticated calls use "Authorization: Bearer <token>"
#
# Requires: curl, jq, docker compose (run from the backend repo root).

set -u

BASE="${BASE:-http://localhost:8080}"
CHAIN_NAME="${CHAIN_NAME:-stellar}"
SETTLE="${SETTLE:-6}"
WAIT_HALT="${WAIT_HALT:-20}"
WAIT_RESUME="${WAIT_RESUME:-15}"
REASON="adm-4 live check $(date -u +%Y-%m-%dT%H:%M:%SZ)"

OUT_DIR="scripts/out"
mkdir -p "$OUT_DIR"
LOG="$OUT_DIR/adm4-live-check-$(date -u +%Y%m%dT%H%M%SZ).log"
exec > >(tee "$LOG") 2>&1

PASS=0
FAIL=0
TOKEN=""
CHAIN_ID=""
HALTED_BY_US=0
T0="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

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

auth() { curl -s "$@" -H "Authorization: Bearer $TOKEN"; }

# chain_obj prints the compact JSON object for CHAIN_NAME from /admin/chain-health.
chain_obj() {
  auth "$BASE/admin/chain-health" | jq -c --arg n "$CHAIN_NAME" '
    (if type == "array" then . else (.data // .items // .chains // []) end)
    | map(select(.name == $n)) | first // empty'
}
# Field extractors work on key patterns so the script does not depend on exact names.
height_of() { jq -r 'to_entries | map(select(.key | test("height"))) | first | .value // empty'; }
status_of() { jq -r 'to_entries | map(select(.key | test("status"))) | first | .value // empty'; }

post_code() { # post_code <path> [json-body] -> prints HTTP status, body to /tmp/adm4.body
  if [ $# -ge 2 ]; then
    curl -s -o /tmp/adm4.body -w '%{http_code}' -X POST "$BASE$1" \
      -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$2"
  else
    curl -s -o /tmp/adm4.body -w '%{http_code}' -X POST "$BASE$1" \
      -H "Authorization: Bearer $TOKEN"
  fi
}

# Never leave the chain halted if the script dies midway.
cleanup() {
  if [ "$HALTED_BY_US" = "1" ] && [ -n "$TOKEN" ] && [ -n "$CHAIN_ID" ]; then
    echo
    echo "== cleanup: chain still halted by this script, resuming"
    post_code "/admin/chains/$CHAIN_ID/resume" >/dev/null
  fi
}
trap cleanup EXIT

summary() {
  echo
  echo "== summary: $PASS passed, $FAIL failed"
  echo "log: $LOG"
  [ "$FAIL" -eq 0 ]
}

# ---------------------------------------------------------------- 0. preflight
step "0. preflight"
code=$(curl -s -o /dev/null -w '%{http_code}' "$BASE/healthz")
if [ "$code" = "200" ]; then ok "API reachable at $BASE"; else
  bad "GET /healthz returned $code"
  summary
  exit 1
fi
echo "  ingester recent log:"
docker compose logs --tail=5 ingester 2>&1 | sed 's/^/    /'

# ---------------------------------------------------------------- 1. login
step "1. login"
: "${ADMIN_EMAIL:?set ADMIN_EMAIL}"
if [ -z "${ADMIN_PASSWORD:-}" ]; then
  read -rsp "password for $ADMIN_EMAIL: " ADMIN_PASSWORD
  echo
fi
resp=$(jq -n --arg e "$ADMIN_EMAIL" --arg p "$ADMIN_PASSWORD" '{email:$e,password:$p}' |
  curl -s -X POST "$BASE/admin/login" -H 'Content-Type: application/json' -d @-)
unset ADMIN_PASSWORD
TOKEN=$(echo "$resp" | jq -r '.token // .session_token // .access_token // empty')
if [ -n "$TOKEN" ]; then ok "logged in (token ${TOKEN:0:6}...)"; else
  bad "no token in login response: $(echo "$resp" | jq -c 'del(.token)' 2>/dev/null)"
  summary
  exit 1
fi

# ---------------------------------------------------------------- 2. baseline
step "2. baseline chain health ($CHAIN_NAME)"
obj=$(chain_obj)
if [ -z "$obj" ]; then
  bad "chain '$CHAIN_NAME' not found in /admin/chain-health (set CHAIN_NAME)"
  summary
  exit 1
fi
echo "$obj" | jq .
CHAIN_ID=$(echo "$obj" | jq -r '.chain_id // .id')
H0=$(echo "$obj" | height_of)
S0=$(echo "$obj" | status_of)
[ -n "$CHAIN_ID" ] && ok "chain id $CHAIN_ID" || bad "could not read chain id"
[ -n "$H0" ] && ok "cursor height $H0, status $S0" || bad "could not read a *height* field from the response"
if [ "$S0" = "halted" ]; then
  bad "chain is already halted; resume it first"
  summary
  exit 1
fi

# ---------------------------------------------------------------- 3. halt
step "3. halt"
code=$(post_code "/admin/chains/$CHAIN_ID/halt" "$(jq -n --arg r "$REASON" '{reason:$r}')")
if [ "$code" = "204" ]; then
  ok "halt -> 204"
  HALTED_BY_US=1
else
  bad "halt -> $code: $(cat /tmp/adm4.body)"
  summary
  exit 1
fi

echo "  waiting ${SETTLE}s for the runner to reach a block boundary..."
sleep "$SETTLE"
obj=$(chain_obj)
echo "$obj" | jq .
S1=$(echo "$obj" | status_of)
H1=$(echo "$obj" | height_of)
[ "$S1" = "halted" ] && ok "chain-health reports halted" || bad "status is '$S1', expected halted"
echo "$obj" | grep -q "adm-4 live check" && ok "halt reason visible on chain-health" || bad "halt reason not visible on chain-health"

# ---------------------------------------------------------------- 4. cursor frozen
step "4. cursor must not move while halted (waiting ${WAIT_HALT}s, ~$((WAIT_HALT / 5)) ledgers)"
sleep "$WAIT_HALT"
obj=$(chain_obj)
echo "$obj" | jq .
H2=$(echo "$obj" | height_of)
if [ -n "$H1" ] && [ "$H1" = "$H2" ]; then ok "cursor frozen at $H2"; else bad "cursor moved while halted: $H1 -> $H2"; fi

# ---------------------------------------------------------------- 5. conflicts
step "5. halting an already-halted chain -> 409"
code=$(post_code "/admin/chains/$CHAIN_ID/halt" '{"reason":"second halt"}')
[ "$code" = "409" ] && ok "second halt -> 409" || bad "second halt -> $code"

step "5b. halt without a reason -> 400 (checked on a halted chain, so expect 400 or 409)"
code=$(post_code "/admin/chains/$CHAIN_ID/halt" '{"reason":"  "}')
echo "  returned $code (400 = validation first, 409 = state check first)"

# ---------------------------------------------------------------- 6. resume
step "6. resume"
TRESUME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
code=$(post_code "/admin/chains/$CHAIN_ID/resume")
if [ "$code" = "204" ]; then
  ok "resume -> 204"
  HALTED_BY_US=0
else bad "resume -> $code: $(cat /tmp/adm4.body)"; fi

step "6b. resuming a non-halted chain -> 409"
code=$(post_code "/admin/chains/$CHAIN_ID/resume")
[ "$code" = "409" ] && ok "second resume -> 409" || bad "second resume -> $code"

# ---------------------------------------------------------------- 7. cursor advances
step "7. cursor must advance again (waiting ${WAIT_RESUME}s)"
sleep "$WAIT_RESUME"
obj=$(chain_obj)
echo "$obj" | jq .
H3=$(echo "$obj" | height_of)
S3=$(echo "$obj" | status_of)
if [ -n "$H3" ] && [ -n "$H2" ] && [ "$H3" -gt "$H2" ] 2>/dev/null; then ok "cursor advanced $H2 -> $H3"; else bad "cursor did not advance after resume: $H2 -> $H3"; fi
[ "$S3" != "halted" ] && ok "status is '$S3' (not halted)" || bad "still halted after resume"

# ---------------------------------------------------------------- 8. evidence
step "8. ingester log since the start of this run (stream start lines are the key evidence)"
echo "  expect the first 'block stream started' after $TRESUME to show from_height = $H2 + 1"
docker compose logs --since "$T0" ingester 2>&1 | tail -40 | sed 's/^/    /'

step "9. audit rows (halt + resume, with before/after detail)"
docker compose exec -T postgres sh -c \
  'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT created_at, action, entity_type, detail FROM admin_audit_log ORDER BY created_at DESC LIMIT 4;"' 2>&1 | sed 's/^/    /'

summary
