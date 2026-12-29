#!/usr/bin/env bash
# Runs the API suite against a throwaway stack (app + Postgres + Redis) on its
# own Docker network, then removes it. Safe on a host that also runs a real
# Castrarium: nothing is shared with it and the app gets no Docker socket, so
# Gluetun/qBittorrent actions cannot reach real containers.
#
# Usage: run_isolated.sh [ui]   -- "ui" runs the Playwright specs instead.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "$SCRIPT_DIR/../.." && pwd)"
command -v cygpath >/dev/null && REPO="$(cygpath -m "$REPO")"

ID="apitest-$$"
IMAGE="castrarium-apitest:local"
API_KEY="isolated-test-key-$$"

cleanup() {
  docker rm -f -v "$ID-app" "$ID-db" "$ID-redis" "$ID-ui" >/dev/null 2>&1 || true
  docker network rm "$ID" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker build -q -t "$IMAGE" "$REPO" >/dev/null
docker network create "$ID" >/dev/null
docker run -d --name "$ID-db" --network "$ID" \
  -e POSTGRES_USER=castrarium -e POSTGRES_PASSWORD=castrarium -e POSTGRES_DB=castrarium \
  postgres:19 >/dev/null
docker run -d --name "$ID-redis" --network "$ID" redis:7-alpine >/dev/null

# -h forces TCP, which Postgres only opens once first-boot init has finished.
for _ in $(seq 60); do
  docker exec "$ID-db" pg_isready -q -h 127.0.0.1 -U castrarium && break
  sleep 1
done

docker run -d --name "$ID-app" --network "$ID" -p 127.0.0.1::5055 \
  -e DB_HOST="$ID-db" -e DB_USER=castrarium -e DB_PASS=castrarium -e DB_NAME=castrarium \
  -e REDIS_ADDR="$ID-redis:6379" -e API_KEY="$API_KEY" \
  "$IMAGE" >/dev/null

BASE_URL="http://$(docker port "$ID-app" 5055/tcp | head -1)"
for _ in $(seq 90); do
  curl -sf -o /dev/null "$BASE_URL/api/v1/settings/public" && break
  sleep 1
done
# The API key acts as user 1, which normally comes from a first Plex sign-in.
docker exec "$ID-db" psql -q -v ON_ERROR_STOP=1 -U castrarium -d castrarium \
  -c "INSERT INTO \"user\" (email, username, permissions) VALUES ('admin@apitest.local', 'apitest-admin', 2)"
MSYS_NO_PATHCONV=1 docker exec "$ID-app" mkdir -p /data # Git Bash would rewrite /data

if [[ "${1:-}" == "ui" ]]; then
  PW_VERSION=1.49.1
  # Skip the setup wizard and seed a login session instead of a Plex sign-in.
  curl -sSf -o /dev/null -X POST -H "X-API-Key: $API_KEY" "$BASE_URL/api/v1/settings/initialize"
  docker exec "$ID-db" psql -q -v ON_ERROR_STOP=1 -U castrarium -d castrarium \
    -c "INSERT INTO session (id, user_id, expires_at) SELECT 'uitest-session', id, now() + interval '1 day' FROM \"user\" LIMIT 1"
  mkdir -p "$SCRIPT_DIR/../evidence/ui"
  EVIDENCE="$(cd "$SCRIPT_DIR/../evidence/ui" && pwd)"
  command -v cygpath >/dev/null && EVIDENCE="$(cygpath -m "$EVIDENCE")"
  MSYS_NO_PATHCONV=1 docker run --rm --name "$ID-ui" --network "$ID" --shm-size=1g \
    -v "$REPO/test/ui:/src:ro" -v "$EVIDENCE:/evidence" \
    -e CASTRARIUM_BASE_URL="http://$ID-app:5055" \
    "mcr.microsoft.com/playwright:v$PW_VERSION-noble" bash -c "
      mkdir /work && cp -r /src/specs /src/playwright.config.ts /work && cd /work &&
      npm init -y >/dev/null && npm install --silent @playwright/test@$PW_VERSION &&
      printf '{\"cookies\":[{\"name\":\"castrarium.sid\",\"value\":\"uitest-session\",\"domain\":\"%s\",\"path\":\"/\",\"expires\":-1,\"httpOnly\":true,\"secure\":false,\"sameSite\":\"Lax\"}],\"origins\":[]}' $ID-app > storageState.json &&
      npx playwright test --reporter=line --output=/evidence/test-results"
  exit
fi

status=0
CASTRARIUM_BASE_URL="$BASE_URL" CASTRARIUM_API_KEY="$API_KEY" RUN_DESTRUCTIVE_TESTS=false \
  bash "$SCRIPT_DIR/run_all.sh" || status=$?
if [[ "$status" -ne 0 ]]; then
  docker logs --tail 60 "$ID-app" >&2
fi
exit "$status"
