#!/usr/bin/env bash
# Go vet, then test/go_test.sh (race detector, no skips, coverage floor), in a throwaway
# container -- no local Go toolchain needed. See test/README.md.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Git Bash on Windows needs a Windows-style path for the bind mount.
command -v cygpath >/dev/null && REPO="$(cygpath -m "$REPO")"

# The database tests empty their tables, so they get a Postgres of their own.
ID="unittest-$$"
cleanup() {
  docker rm -f -v "$ID-db" >/dev/null 2>&1 || true
  docker network rm "$ID" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker network create "$ID" >/dev/null
docker run -d --name "$ID-db" --network "$ID" -e POSTGRES_PASSWORD=test postgres:19 >/dev/null
for _ in $(seq 60); do
  docker exec "$ID-db" pg_isready -q -h 127.0.0.1 -U postgres && break
  sleep 1
done

docker build -q -t castrarium-gotest - < "$REPO/test/Dockerfile" >/dev/null

MSYS_NO_PATHCONV=1 docker run --rm --network "$ID" \
  -e TEST_DATABASE_URL="postgres://postgres:test@$ID-db:5432/postgres" \
  -v "$REPO:/src:ro" \
  -v castrarium-gomod-cache:/go/pkg/mod \
  -w /src \
  castrarium-gotest sh -c '
    go vet ./... &&
    sh test/go_test.sh'
