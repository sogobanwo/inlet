#!/usr/bin/env bash
# OPS-1 chaos test: breaks the stack on purpose and checks that each runbook
# alert fires, carries its runbook link, reaches Alertmanager, and resolves.
#
#   A. halted adapter        -> InletChainLagging       (real halt via the admin API)
#   B. dead webhook endpoint -> InletWebhookBacklog     (throwaway endpoint + backdated pending event)
#   C. aged unrouted row     -> InletReconciliationSLA  (throwaway account + 49h-old unrouted transfer)
#   D. (opt-in) exporter down-> InletMetricsStale       (WITH_EXPORTER_STOP=1; adds ~5 minutes)
#
# Everything it creates is removed again, and the chain is resumed even if the
# script dies. The append-only audit log keeps the halt/resume rows by design.
#
# Usage (stack running with the monitoring profile):
#   docker compose --profile monitoring up --build -d exporter prometheus alertmanager
#   ADMIN_EMAIL=you@example.com ./scripts/chaos-alerts.sh
#
# Optional env: BASE (http://localhost:8080), PROM (http://localhost:9090),
#   AM (http://localhost:9093), CHAIN_NAME (stellar), ADMIN_PASSWORD.
#
# Run it against a development stack only: it halts a chain for a few minutes.
# Requires: curl, jq, docker compose (run from the backend repo root).

set -u

BASE="${BASE:-http://localhost:8080}"
PROM="${PROM:-http://localhost:9090}"
AM="${AM:-http://localhost:9093}"
CHAIN_NAME="${CHAIN_NAME:-stellar}"

OUT_DIR="scripts/out"
mkdir -p "$OUT_DIR"
LOG="$OUT_DIR/chaos-alerts-$(date -u +%Y%m%dT%H%M%SZ).log"
exec > >(tee "$LOG") 2>&1

PASS=0
FAIL=0
TOKEN=""
CHAIN_ID=""
HALTED=0
EXPORTER_STOPPED=0
FIX_USER_ID=""
FIX_ACCOUNT_ID=""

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

# alert_state <alertname> [label-key label-value] -> none | pending | firing (Prometheus)
alert_state() {
  curl -fs "$PROM/api/v1/alerts" | jq -r --arg n "$1" --arg k "${2:-}" --arg v "${3:-}" '
    [.data.alerts[] | select(.labels.alertname == $n) | select($k == "" or .labels[$k] == $v) | .state]
    | (if index("firing") then "firing" elif length > 0 then "pending" else "none" end)'
}

# wait_state <timeout-s> <want> <alertname> [label-key label-value]
wait_state() {
  local timeout="$1" want="$2"
  shift 2
  local start=$SECONDS state
  while [ $((SECONDS - start)) -lt "$timeout" ]; do
    state=$(alert_state "$@" 2>/dev/null || echo unknown)
    if [ "$state" = "$want" ]; then
      echo "    ($want after $((SECONDS - start))s)"
      return 0
    fi
    sleep 5
  done
  echo "    (still '$state' after ${timeout}s)"
  return 1
}

# am_alert <alertname> [label-key label-value] -> the active alert JSON from Alertmanager (empty if none)
am_alert() {
  curl -fs "$AM/api/v2/alerts?active=true" | jq -c --arg n "$1" --arg k "${2:-}" --arg v "${3:-}" '
    map(select(.labels.alertname == $n) | select($k == "" or .labels[$k] == $v)) | first // empty'
}

# check_delivery <alertname> <runbook-fragment> [label-key label-value]
check_delivery() {
  local n="$1" frag="$2"
  shift 2
  local a url
  a=$(am_alert "$n" "$@")
  if [ -n "$a" ]; then ok "$n reached Alertmanager"; else
    bad "$n did not reach Alertmanager"
    return
  fi
  url=$(echo "$a" | jq -r '.annotations.runbook_url // empty')
  case "$url" in
  *"#$frag") ok "runbook link: $url" ;;
  *) bad "runbook_url is '$url', expected to end with #$frag" ;;
  esac
}

cleanup() {
  echo
  echo "== cleanup"
  if [ "$HALTED" = "1" ] && [ -n "$TOKEN" ] && [ -n "$CHAIN_ID" ]; then
    echo "  resuming the chain"
    curl -s -o /dev/null -X POST "$BASE/admin/chains/$CHAIN_ID/resume" -H "Authorization: Bearer $TOKEN"
  fi
  if [ "$EXPORTER_STOPPED" = "1" ]; then
    echo "  restarting the exporter"
    docker compose start exporter >/dev/null 2>&1
  fi
  if [ -n "$FIX_USER_ID" ]; then
    echo "  deleting the throwaway customer, endpoint and events"
    echo "DELETE FROM users WHERE id = '$FIX_USER_ID';" | psql_run >/dev/null 2>&1
  fi
  if [ -n "$FIX_ACCOUNT_ID" ]; then
    echo "  deleting the throwaway account and its transfer"
    echo "DELETE FROM monitored_accounts WHERE id = '$FIX_ACCOUNT_ID';" | psql_run >/dev/null 2>&1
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
curl -fs "$PROM/-/ready" >/dev/null && ok "Prometheus ready" || {
  bad "Prometheus not ready at $PROM (start the monitoring profile)"
  summary
  exit 1
}
curl -fs "$AM/-/ready" >/dev/null && ok "Alertmanager ready" || {
  bad "Alertmanager not ready at $AM"
  summary
  exit 1
}
health=$(curl -fs "$PROM/api/v1/targets" | jq -r '[.data.activeTargets[] | select(.labels.job == "inlet-exporter") | .health] | first // "missing"')
[ "$health" = "up" ] && ok "exporter target is up" || {
  bad "exporter target is '$health'"
  summary
  exit 1
}
n=$(curl -fs "$PROM/api/v1/query" --data-urlencode "query=inlet_chain_cursor_age_seconds{chain=\"$CHAIN_NAME\"}" | jq '.data.result | length')
[ "$n" = "1" ] && ok "inlet_chain_cursor_age_seconds exists for $CHAIN_NAME" || {
  bad "no cursor-age series for chain '$CHAIN_NAME'"
  summary
  exit 1
}

: "${ADMIN_EMAIL:?set ADMIN_EMAIL}"
if [ -z "${ADMIN_PASSWORD:-}" ]; then
  read -rsp "password for $ADMIN_EMAIL: " ADMIN_PASSWORD
  echo
fi
TOKEN=$(jq -n --arg e "$ADMIN_EMAIL" --arg p "$ADMIN_PASSWORD" '{email:$e,password:$p}' |
  curl -s -X POST "$BASE/admin/login" -H 'Content-Type: application/json' -d @- |
  jq -r '.token // .session_token // .access_token // empty')
unset ADMIN_PASSWORD
[ -n "$TOKEN" ] && ok "logged in" || {
  bad "login failed"
  summary
  exit 1
}
CHAIN_ID=$(curl -s "$BASE/admin/chain-health" -H "Authorization: Bearer $TOKEN" | jq -r --arg n "$CHAIN_NAME" 'map(select(.name == $n)) | first | .chain_id // empty')
[ -n "$CHAIN_ID" ] && ok "chain $CHAIN_NAME = $CHAIN_ID" || {
  bad "chain not found via the admin API"
  summary
  exit 1
}

step "1. baseline: nothing we are about to trigger may already be firing"
for a in InletReconciliationSLA InletMetricsStale; do
  s=$(alert_state "$a")
  [ "$s" = "none" ] && ok "$a is not active" || {
    bad "$a is already $s; clear it first or the test proves nothing"
    summary
    exit 1
  }
done
for spec in "InletChainLagging chain $CHAIN_NAME"; do
  # shellcheck disable=SC2086
  s=$(alert_state $spec)
  [ "$s" = "none" ] && ok "InletChainLagging for $CHAIN_NAME is not active" || {
    bad "InletChainLagging for $CHAIN_NAME is already $s"
    summary
    exit 1
  }
done

# ---------------------------------------------------------------- A. halted adapter
step "A. halted adapter -> InletChainLagging"
code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/admin/chains/$CHAIN_ID/halt" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"reason":"OPS-1 chaos test"}')
if [ "$code" = "204" ]; then
  ok "chain halted (204)"
  HALTED=1
else
  bad "halt returned $code"
  summary
  exit 1
fi
echo "  waiting for cursor age > 5x block time sustained for the rule's 1m (expect ~2 minutes)..."
if wait_state 300 firing InletChainLagging chain "$CHAIN_NAME"; then ok "InletChainLagging is firing for $CHAIN_NAME"; else bad "InletChainLagging never fired"; fi
check_delivery InletChainLagging runbook-chain-lagging chain "$CHAIN_NAME"

code=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/admin/chains/$CHAIN_ID/resume" -H "Authorization: Bearer $TOKEN")
if [ "$code" = "204" ]; then
  ok "chain resumed (204)"
  HALTED=0
else bad "resume returned $code"; fi
echo "  waiting for the ingester to catch up and the alert to clear..."
if wait_state 240 none InletChainLagging chain "$CHAIN_NAME"; then ok "InletChainLagging resolved after resume"; else bad "InletChainLagging did not resolve"; fi

# ---------------------------------------------------------------- B. dead endpoint
step "B. dead webhook endpoint -> InletWebhookBacklog"
FIX_USER_ID=$(echo "INSERT INTO users (email) VALUES ('chaos-$(date +%s)@example.com') RETURNING id;" | psql_run | head -1)
EP_ID=$(echo "INSERT INTO webhook_endpoints (user_id, url, signing_secret) VALUES ('$FIX_USER_ID', 'https://chaos-dead-endpoint.invalid/hook', 'whsec_chaos') RETURNING id;" | psql_run | head -1)
if [ -n "$FIX_USER_ID" ] && [ -n "$EP_ID" ]; then ok "throwaway endpoint $EP_ID"; else
  bad "could not create the fixture"
  summary
  exit 1
fi
# Pending for 2h, mid-backoff, with the next retry a day away. A far-future
# next_retry_at keeps the event pending and unclaimed whatever the dispatcher
# does with an unresolvable host, so the scenario is deterministic.
echo "INSERT INTO webhook_events (webhook_endpoint_id, event_type, payload, retry_count, last_attempted_at, next_retry_at, failure_reason, created_at)
      VALUES ('$EP_ID', 'tx.confirmed', '{\"chaos\": true}'::jsonb, 2, now() - interval '1 hour', now() + interval '1 day', 'chaos: simulated dead endpoint', now() - interval '2 hours');" | psql_run >/dev/null
ok "inserted a pending event backdated 2h"
if wait_state 150 firing InletWebhookBacklog endpoint_id "$EP_ID"; then ok "InletWebhookBacklog is firing for the endpoint"; else bad "InletWebhookBacklog never fired"; fi
check_delivery InletWebhookBacklog runbook-webhook-backlog endpoint_id "$EP_ID"

echo "DELETE FROM users WHERE id = '$FIX_USER_ID';" | psql_run >/dev/null && FIX_USER_ID=""
if wait_state 150 none InletWebhookBacklog endpoint_id "$EP_ID"; then ok "InletWebhookBacklog resolved once the endpoint was gone"; else bad "InletWebhookBacklog did not resolve"; fi

# ---------------------------------------------------------------- C. aged unrouted row
step "C. aged unrouted row -> InletReconciliationSLA"
CHAIN_UUID="$CHAIN_ID"
ADDR="G$(LC_ALL=C tr -dc 'A-Z2-7' </dev/urandom | head -c 55)"
FIX_ACCOUNT_ID=$(echo "INSERT INTO monitored_accounts (chain_id, address) VALUES ('$CHAIN_UUID', '$ADDR') RETURNING id;" | psql_run | head -1)
ASSET_ID=$(echo "SELECT id FROM assets WHERE chain_id = '$CHAIN_UUID' AND symbol = 'XLM' LIMIT 1;" | psql_run | head -1)
if [ -n "$FIX_ACCOUNT_ID" ] && [ -n "$ASSET_ID" ]; then ok "throwaway account $FIX_ACCOUNT_ID"; else
  bad "could not create the fixture (account='$FIX_ACCOUNT_ID' asset='$ASSET_ID')"
  summary
  exit 1
fi
echo "INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index, from_address, to_address, amount_raw, status, created_at)
      VALUES ('$CHAIN_UUID', '$FIX_ACCOUNT_ID', '$ASSET_ID', 'chaos-$(date +%s)', 0,
              'GFROM0000000000000000000000000000000000000000000000000000',
              'GTO00000000000000000000000000000000000000000000000000000', 50000000, 'pending', now() - interval '49 hours');" | psql_run >/dev/null
ok "inserted an unrouted transfer backdated 49h (no case, no assignee)"
if wait_state 150 firing InletReconciliationSLA; then ok "InletReconciliationSLA is firing"; else bad "InletReconciliationSLA never fired"; fi
check_delivery InletReconciliationSLA runbook-reconciliation-sla

echo "DELETE FROM monitored_accounts WHERE id = '$FIX_ACCOUNT_ID';" | psql_run >/dev/null && FIX_ACCOUNT_ID=""
if wait_state 150 none InletReconciliationSLA; then ok "InletReconciliationSLA resolved once the row was gone"; else bad "InletReconciliationSLA did not resolve"; fi

# ---------------------------------------------------------------- D. exporter down (opt-in)
if [ "${WITH_EXPORTER_STOP:-0}" = "1" ]; then
  step "D. exporter down -> InletMetricsStale (the pipeline watching itself)"
  docker compose stop exporter >/dev/null 2>&1 && EXPORTER_STOPPED=1
  echo "  waiting for the for-duration (expect ~3 minutes)..."
  if wait_state 360 firing InletMetricsStale; then ok "InletMetricsStale is firing"; else bad "InletMetricsStale never fired"; fi
  check_delivery InletMetricsStale runbook-alerting-pipeline
  docker compose start exporter >/dev/null 2>&1 && EXPORTER_STOPPED=0
  if wait_state 180 none InletMetricsStale; then ok "InletMetricsStale resolved after the exporter came back"; else bad "InletMetricsStale did not resolve"; fi
else
  step "D. exporter down -> InletMetricsStale"
  echo "  SKIPPED: set WITH_EXPORTER_STOP=1 to include it (adds ~5 minutes)"
fi

summary
