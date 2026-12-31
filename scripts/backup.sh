#!/usr/bin/env bash
# Backs up the database, and proves that the backup can be restored.
# See "Backups" in docs/HOSTING.md.
#
#   backup.sh           save a backup, keep the newest 14, copy it off the server
#   backup.sh verify    also restore it into a scratch database and compare
#
# BACKUP_REMOTE is an rclone destination such as r2:inlet-backups.
set -euo pipefail
umask 077

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="${BACKUP_DIR:-$HOME/backups}"
keep=14
container="${POSTGRES_CONTAINER:-backend-postgres-1}"
docker="${DOCKER:-sudo docker}"

setting() { sed -n "s/^$1=//p" "$repo/backend/.env" | tail -1; }
user="${POSTGRES_USER:-$(setting POSTGRES_USER)}"
db="${POSTGRES_DB:-$(setting POSTGRES_DB)}"
pg() { $docker exec -i "$container" "$@"; }

mkdir -p "$dir"
file="$dir/inlet-$(date -u +%Y%m%dT%H%M%SZ).dump"
pg pg_dump -U "$user" --format=custom "$db" >"$file.part"
pg pg_restore --list <"$file.part" >/dev/null # refuses a cut-off file
mv "$file.part" "$file"
echo "saved $file ($(du -h "$file" | cut -f1))"

if [[ "${1:-}" == verify ]]; then
  scratch="inlet_restore_check"
  counts="SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM transactions), (SELECT count(*) FROM api_keys), (SELECT max(version) FROM schema_migrations)"
  pg dropdb -U "$user" --if-exists "$scratch"
  pg createdb -U "$user" "$scratch"
  pg pg_restore -U "$user" --dbname="$scratch" --exit-on-error <"$file"
  live="$(pg psql -U "$user" -d "$db" -Atc "$counts")"
  restored="$(pg psql -U "$user" -d "$scratch" -Atc "$counts")"
  pg dropdb -U "$user" "$scratch"
  echo "live     $live"
  echo "restored $restored"
  # Deposits may land in between, so only an empty or older schema is a failure.
  [[ "${live##*|}" == "${restored##*|}" && "${restored%%|*}" != 0 ]] || { echo "the restored copy doesn't match" >&2; exit 1; }
fi

if [[ -n "${BACKUP_REMOTE:-}" ]]; then
  rclone copy "$file" "$BACKUP_REMOTE"
  rclone delete --min-age 30d "$BACKUP_REMOTE"
  echo "copied to $BACKUP_REMOTE"
fi

# Only after everything above worked, so failures never eat into the old ones.
ls -1t "$dir"/inlet-*.dump | tail -n +$((keep + 1)) | while read -r old; do rm -- "$old"; done
