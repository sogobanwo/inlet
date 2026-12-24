#!/usr/bin/env bash
set -euo pipefail

if [ -f .env ]; then
  set -a
  source .env
  set +a
fi

: "${POSTGRES_USER:?set in .env}"
: "${POSTGRES_DB:?set in .env}"

# Allow passing a custom EMAIL, defaulting to sdktest@inlet.example
EMAIL="${EMAIL:-sdktest@inlet.example}"
RAW_KEY="inlet_sandbox_$(openssl rand -hex 16)"
KEY_HASH=$(printf '%s' "$RAW_KEY" | openssl dgst -sha256 -hex | awk '{print $2}')

USER_ID=$(docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -q -tA -c "
  INSERT INTO users (email) VALUES ('${EMAIL}')
  ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
  RETURNING id;
" | head -n 1 | xargs)

docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -q -c "
  UPDATE api_keys SET active = false WHERE user_id = '${USER_ID}';
" >/dev/null

docker compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -q -c "
  INSERT INTO api_keys (user_id, key_hash, environment, active)
  VALUES ('${USER_ID}', '${KEY_HASH}', 'sandbox', true);
" >/dev/null

echo "email:   ${EMAIL}"
echo "user_id: ${USER_ID}"
echo "RAW_KEY: ${RAW_KEY}"
