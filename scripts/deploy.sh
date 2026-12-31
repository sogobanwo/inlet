#!/usr/bin/env bash
# Deploys a commit of main on the demo server. Installed as ~/deploy.sh; see
# "Deploy on every push" in docs/HOSTING.md.
#
#   deploy.sh [commit]     default: the newest commit on main
#
# Over the GitHub deploy key the commit arrives in SSH_ORIGINAL_COMMAND.
set -euo pipefail

repo="$HOME/inlet"

compose() {
  (cd "$repo/backend" && sudo docker compose \
    -f docker-compose.yml -f docker-compose.demo.yml --profile anchor "$@" </dev/null)
}

# Every service in the checked-out version, except the ones the demo doesn't run.
list_services() {
  mapfile -t services < <(compose config --services | grep -vE '^(postgres|migrate|exporter|evm-.*)$')
  [[ ${#services[@]} -gt 0 ]]
}

# One at a time: building every app at once can use up the server's memory.
build() {
  list_services || return 1
  local service
  for service in "${services[@]}"; do
    echo "building $service"
    compose build --quiet "$service" || return 1
  done
}

# Starts the services, then waits until the pages answer and nothing is restarting.
start() {
  # A new container for migrate, so new migrations run.
  compose up -d --no-build --force-recreate migrate || return 1
  compose up -d --no-build "${services[@]}" || return 1
  local try path ok
  for try in {1..30}; do
    sleep 3
    ok=1
    for path in "${pages[@]}"; do
      compose exec -T dashboard wget -q -O /dev/null "http://127.0.0.1:3000$path" 2>/dev/null || ok=0
    done
    [[ -z "$(compose ps -aq --status restarting --status exited "${services[@]}")" ]] || ok=0
    # Not before the fifth try: a service that crashes at start needs time to show it.
    if [[ $ok == 1 && $try -ge 5 ]]; then return 0; fi
  done
  return 1
}

main() {
  local want="${SSH_ORIGINAL_COMMAND:-${1:-}}"
  if [[ -n "$want" && ! "$want" =~ ^[0-9a-f]{40}$ ]]; then
    echo "expected a full commit id" >&2
    exit 2
  fi

  exec 9>"$HOME/.deploy.lock"
  flock -w 1500 9 || { echo "another deploy is still running" >&2; exit 1; }

  cd "$repo"
  git fetch --quiet origin main
  want="${want:-$(git rev-parse origin/main)}"
  git merge-base --is-ancestor "$want" origin/main || { echo "$want is not on main" >&2; exit 2; }

  local old live
  old="$(git rev-parse HEAD)"
  live="$(cat "$HOME/.deployed" 2>/dev/null || true)"
  if [[ -n "${SSH_ORIGINAL_COMMAND:-}" && -n "$live" ]] && git merge-base --is-ancestor "$want" "$live"; then
    echo "already live: $live"
    exit 0
  fi

  echo "deploying $want (was $old)"
  git checkout --quiet --detach "$want"
  if ! build; then
    git checkout --quiet --detach "$old"
    echo "build failed; the running version was not touched" >&2
    exit 1
  fi
  pages=(/ /signin /shop /staff/signin /docs)
  if ! start; then
    echo "the new version is not healthy; going back to $old" >&2
    compose ps -a >&2
    git checkout --quiet --detach "$old"
    pages=(/signin)
    build && start || echo "going back failed too" >&2
    exit 1
  fi

  echo "$want" >"$HOME/.deployed"
  sudo docker image prune --force >/dev/null
  install -m 755 scripts/deploy.sh "$HOME/deploy.sh.new" && mv "$HOME/deploy.sh.new" "$HOME/deploy.sh"
  echo "live: $want"
}

main "$@"
