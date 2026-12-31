#!/usr/bin/env bash
# Gives each service's database login its own random password, in place of the
# defaults in this repository. Run once on the server, then again to change them.
# See "Database passwords" in docs/HOSTING.md.
set -euo pipefail
umask 077

cd "$(dirname "${BASH_SOURCE[0]}")/../backend"
docker="${DOCKER:-sudo docker}"
container="${POSTGRES_CONTAINER:-backend-postgres-1}"
user="$(sed -n 's/^POSTGRES_USER=//p' .env | tail -1)"
db="$(sed -n 's/^POSTGRES_DB=//p' .env | tail -1)"

sql="" lines=""
for role in api ingester anchorer webhook poller metrics admin; do
  password="$(openssl rand -hex 24)"
  sql+="ALTER ROLE svc_$role WITH PASSWORD '$password';"$'\n'
  lines+="SVC_$(tr '[:lower:]' '[:upper:]' <<<"$role")_PASSWORD=$password"$'\n'
done

# The new .env is ready before the database changes, so the two can't disagree
# for longer than a restart.
{ grep -v '^SVC_[A-Z]*_PASSWORD=' .env; printf '%s' "$lines"; } >.env.new
$docker exec -i "$container" psql -U "$user" -d "$db" -q --single-transaction -v ON_ERROR_STOP=1 <<<"$sql"
mv .env.new .env
echo "New passwords are set. Now restart the services: docker compose ... up -d --no-build"
