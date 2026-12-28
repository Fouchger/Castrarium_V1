#!/usr/bin/env bash
#
# Tests scripts/upgrade-postgres.sh against real postgres containers (#717).
# Needs Linux, root (the data folders belong to the containers) and Docker.
# Run it on a machine or VM with nothing named castrarium-pg-upgrade-* running.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/scripts/upgrade-postgres.sh"
OLD=18
NEW=19
WORK="$(mktemp -d)"
PROJECT="pgupgradetest$$"

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

cleanup() {
  docker ps -aq --filter "label=com.docker.compose.project=$PROJECT" | xargs -r docker rm -f >/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT

# Every place that runs PostgreSQL uses the same major.
majors="$(grep -ohE 'postgres:[0-9]+' "$ROOT"/docker-compose*.yml "$ROOT"/test/unit.sh "$ROOT"/test/api/run_isolated.sh | sort -u)"
[[ "$majors" == "postgres:$NEW" ]] || fail "more than one PostgreSQL major in use: $majors"

wait_ready() {
  for _ in $(seq 1 120); do
    docker exec "$1" pg_isready -q -h 127.0.0.1 -U castrarium -d castrarium && return 0
    sleep 1
  done
  fail "PostgreSQL did not start in $1"
}

sql() { docker exec "$1" psql -U castrarium -d "${3:-castrarium}" -AtX -v ON_ERROR_STOP=1 -c "$2"; }

# A container standing in for a service of an installed stack.
service() { # name service image [docker run arguments]
  local name="$PROJECT-$1" svc="$2" image="$3"
  shift 3
  docker run -d --name "$name" \
    --label "com.docker.compose.project=$PROJECT" \
    --label "com.docker.compose.service=$svc" \
    -e POSTGRES_USER=castrarium -e POSTGRES_PASSWORD=castrarium -e POSTGRES_DB=castrarium \
    "$@" "$image" >/dev/null
}

install_dir() { # directory
  mkdir -p "$1/appdata/postgres"
}

start_old() { # directory
  service db postgres "postgres:$OLD" -v "$1/appdata/postgres:/var/lib/postgresql"
  wait_ready "$PROJECT-db"
  sql "$PROJECT-db" "CREATE TABLE titles (id serial PRIMARY KEY, name text NOT NULL);
    INSERT INTO titles (name) SELECT 'title ' || g FROM generate_series(1, 500) g;
    CREATE SCHEMA other; CREATE TABLE other.\"Mixed Case\" (v text); INSERT INTO other.\"Mixed Case\" VALUES ('kept');" >/dev/null
}

running() { [[ "$(docker inspect -f '{{.State.Running}}' "$1")" == true ]]; }
remove() { docker rm -f "$PROJECT-db" "$PROJECT-app" >/dev/null 2>&1 || true; }

echo "== nothing to do without data"
install_dir "$WORK/new"
bash "$SCRIPT" "$WORK/new" "$NEW"
[[ -z "$(ls -A "$WORK/new/appdata/postgres")" ]] || fail "a new install was changed"

echo "== upgrades a running install"
dir="$WORK/ok"
install_dir "$dir"
start_old "$dir"
sql "$PROJECT-db" "CREATE DATABASE second" >/dev/null
sql "$PROJECT-db" "CREATE TABLE t (i int); INSERT INTO t VALUES (7)" second >/dev/null
# The app holds the old database open while the script runs.
docker run -d --name "$PROJECT-app" --label "com.docker.compose.project=$PROJECT" \
  --label com.docker.compose.service=app --entrypoint sleep "postgres:$OLD" 600 >/dev/null
# The empty folder a refused postgres:19 container leaves.
mkdir -p "$dir/appdata/postgres/$NEW/docker"

# install.sh runs the script with umask 077.
(umask 077 && bash "$SCRIPT" "$dir" "$NEW")

[[ "$(cat "$dir/appdata/postgres/$NEW/docker/PG_VERSION")" == "$NEW" ]] || fail "no PostgreSQL $NEW data"
[[ "$(cat "$dir/appdata/postgres/$OLD/docker/PG_VERSION")" == "$OLD" ]] || fail "the old data is gone"
[[ ! -e "$dir/appdata/postgres/.upgrade" ]] || fail "the staging folder was left behind"
running "$PROJECT-app" && fail "the app was left running on the old database"
running "$PROJECT-db" && fail "the old database was left running"
ls "$dir"/appdata/backups/castrarium/postgres-$OLD-to-$NEW-*/castrarium.dump >/dev/null || fail "no backup"
remove
service db postgres "postgres:$NEW" -v "$dir/appdata/postgres:/var/lib/postgresql"
wait_ready "$PROJECT-db"
[[ "$(sql "$PROJECT-db" "SHOW server_version_num")" == $NEW* ]] || fail "not running $NEW"
[[ "$(sql "$PROJECT-db" "SELECT count(*) FROM titles")" == 500 ]] || fail "rows are missing"
[[ "$(sql "$PROJECT-db" "SELECT v FROM other.\"Mixed Case\"")" == kept ]] || fail "the second schema is missing"
[[ "$(sql "$PROJECT-db" "SELECT i FROM t" second)" == 7 ]] || fail "the second database is missing"
[[ "$(sql "$PROJECT-db" "INSERT INTO titles (name) VALUES ('next') RETURNING id" | head -1)" == 501 ]] || fail "the sequence was not restored"

echo "== a second run does nothing"
bash "$SCRIPT" "$dir" "$NEW"
running "$PROJECT-db" || fail "the second run stopped the database"
remove

echo "== refuses a copy the old data has moved on from"
start_old_again() {
  service db postgres "postgres:$OLD" -v "$dir/appdata/postgres/$OLD:/var/lib/postgresql/$OLD"
  wait_ready "$PROJECT-db"
}
start_old_again
sql "$PROJECT-db" "INSERT INTO titles (name) VALUES ('written after the copy')" >/dev/null
docker stop "$PROJECT-db" >/dev/null
remove
if bash "$SCRIPT" "$dir" "$NEW"; then fail "an out of date copy was accepted"; fi
mv "$dir/appdata/postgres/$NEW" "$WORK/stale"
bash "$SCRIPT" "$dir" "$NEW"
service db postgres "postgres:$NEW" -v "$dir/appdata/postgres:/var/lib/postgresql"
wait_ready "$PROJECT-db"
[[ "$(sql "$PROJECT-db" "SELECT count(*) FROM titles WHERE name = 'written after the copy'")" == 1 ]] ||
  fail "the second copy misses what was written"
remove

echo "== refuses a downgrade"
if bash "$SCRIPT" "$dir" 17; then fail "a downgrade was accepted"; fi

echo "== a failed restore leaves the install as it was"
dir="$WORK/broken"
install_dir "$dir"
start_old "$dir"
# A role the new cluster does not have makes pg_restore fail.
sql "$PROJECT-db" "CREATE ROLE stranger; ALTER TABLE titles OWNER TO stranger" >/dev/null
if bash "$SCRIPT" "$dir" "$NEW"; then fail "the failed restore was reported as success"; fi
[[ ! -e "$dir/appdata/postgres/$NEW" ]] || fail "partial PostgreSQL $NEW data was left in place"
[[ ! -e "$dir/appdata/postgres/.upgrade" ]] || fail "the staging folder was left behind"
running "$PROJECT-db" || fail "the old database was not started again"
wait_ready "$PROJECT-db"
[[ "$(sql "$PROJECT-db" "SELECT count(*) FROM titles")" == 500 ]] || fail "the old data changed"
remove

echo "PASS"
