#!/usr/bin/env bash
#
# Upgrades a Castrarium install's PostgreSQL data to a new major version (#717).
#
#   sudo bash upgrade-postgres.sh <install directory> <new major>
#
# The official postgres image keeps each major in its own folder,
# appdata/postgres/<major>/docker, and refuses to start on a newer major while
# only older data is there. This dumps every database with the old version,
# restores it with the new one into a staging folder, compares the row counts,
# and only then puts the new folder in place. The old folder is never changed
# or removed. Run again after success, it does nothing.
#
# install.sh runs this before it replaces docker-compose.yml. If it fails, the
# containers it stopped are started again.

set -euo pipefail
# install.sh runs with umask 077, which would shut the postgres user out of the
# folders made here. Backups are made private where they are written.
umask 022

die() { printf 'upgrade-postgres: %s\n' "$1" >&2; exit 1; }
say() { printf 'upgrade-postgres: %s\n' "$1"; }

[[ $# -eq 2 ]] || die "usage: upgrade-postgres.sh <install directory> <new major>"
INSTALL_DIR="$(cd "$1" 2>/dev/null && pwd)" || die "no such directory: $1"
NEW="$2"
[[ "$NEW" =~ ^[0-9]+$ ]] || die "not a PostgreSQL major version: $NEW"

DATA="$INSTALL_DIR/appdata/postgres"
STAGE="$DATA/.upgrade"
DB_USER=castrarium
OLD_CONTAINER=castrarium-pg-upgrade-old
NEW_CONTAINER=castrarium-pg-upgrade-new

# --- Is there anything to do? ------------------------------------------
# The state of a cluster: PostgreSQL rewrites this file whenever it runs.
cluster_state() { cksum <"$DATA/$1/docker/global/pg_control"; }

COPIED="$DATA/$NEW/.upgraded-from" # the major copied from, and its state then
if [[ -s "$DATA/$NEW/docker/PG_VERSION" ]]; then
  if [[ -f "$COPIED" ]]; then
    read -r from state <"$COPIED"
    if [[ -f "$DATA/$from/docker/global/pg_control" && "$(cluster_state "$from")" != "$state" ]]; then
      die "PostgreSQL $from has run since its data was copied to $NEW, so the copy is out of date.
  To copy it again, move $DATA/$NEW elsewhere and re-run. To keep the $NEW data, delete $DATA/$from."
    fi
  fi
  exit 0
fi

OLD=""
for f in "$DATA"/*/docker/PG_VERSION; do
  [[ -s "$f" ]] || continue
  v="$(cat "$f")"
  [[ "$v" =~ ^[0-9]+$ ]] || continue
  if [[ -z "$OLD" || "$v" -gt "$OLD" ]]; then OLD="$v"; fi
done
[[ -n "$OLD" ]] || exit 0 # a new install: there is no data yet
[[ "$OLD" -lt "$NEW" ]] || die "the data is PostgreSQL $OLD, which postgres:$NEW cannot open. Downgrades are not supported."

say "PostgreSQL $OLD data found; upgrading it to $NEW."

# Fetch both images while the stack is still running.
for image in "postgres:$OLD" "postgres:$NEW"; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull "$image" >/dev/null || die "could not pull $image"
done

# The dump and the restored copy both need room beside the old data.
used_kb="$(du -sk "$DATA/$OLD" | awk '{print $1}')"
free_kb="$(df -Pk "$DATA" | awk 'NR==2 {print $4}')"
[[ "$free_kb" -gt $((used_kb * 2)) ]] ||
  die "not enough free space: need $((used_kb * 2 / 1024)) MB, have $((free_kb / 1024)) MB"

# --- Stop whatever is using the data -----------------------------------
# Two servers on one data folder corrupt it, so every container mounting it is
# stopped, along with the app and grabber of the same Compose project.
stopped=()
finished=false

running_ids() {
  docker ps -q --filter status=running
  docker ps -q --filter status=restarting
}

# Whether a container mounts the data folder, however the path is spelled.
uses_data() {
  local src
  while IFS= read -r src; do
    [[ -n "$src" && "$src" -ef "$DATA" ]] && return 0
  done < <(docker inspect -f '{{range .Mounts}}{{println .Source}}{{end}}' "$1")
  return 1
}

stop_container() {
  docker stop -t 60 "$1" >/dev/null
  stopped+=("$1")
}

cleanup() {
  docker rm -f "$OLD_CONTAINER" "$NEW_CONTAINER" >/dev/null 2>&1 || true
  rm -rf "$STAGE"
  if [[ "$finished" != true && ${#stopped[@]} -gt 0 ]]; then
    say "failed; your PostgreSQL $OLD data is unchanged. Starting the old containers again."
    docker start "${stopped[@]}" >/dev/null || true
  fi
}
trap cleanup EXIT
trap 'exit 130' INT TERM

docker rm -f "$OLD_CONTAINER" "$NEW_CONTAINER" >/dev/null 2>&1 || true
rm -rf "$STAGE"

projects=()
for id in $(running_ids); do
  if uses_data "$id"; then
    projects+=("$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$id")")
  fi
done
for project in ${projects[@]+"${projects[@]}"}; do
  [[ -n "$project" ]] || continue
  for service in app grabber postgres; do
    for id in $(docker ps -aq \
      --filter "label=com.docker.compose.project=$project" \
      --filter "label=com.docker.compose.service=$service"); do
      state="$(docker inspect -f '{{.State.Status}}' "$id")"
      if [[ "$state" == running || "$state" == restarting ]]; then stop_container "$id"; fi
    done
  done
done
# A database container started outside Compose.
for id in $(running_ids); do
  if uses_data "$id"; then
    stop_container "$id"
  fi
done

# --- Dump from the old version -----------------------------------------
wait_ready() {
  # TCP, not the socket: while initialising, the image runs a temporary server
  # that listens on the socket only and is then restarted.
  for _ in $(seq 1 120); do
    docker exec "$1" pg_isready -q -h 127.0.0.1 -U "$DB_USER" -d postgres && return 0
    [[ "$(docker inspect -f '{{.State.Running}}' "$1")" == true ]] || break
    sleep 1
  done
  docker logs --tail 40 "$1" >&2 || true
  die "PostgreSQL did not start in $1"
}

sql() { # container database statement
  docker exec "$1" psql -U "$DB_USER" -d "$2" -AtX -v ON_ERROR_STOP=1 -c "$3"
}

# Every user table with its exact row count.
row_counts() { # container database
  sql "$1" "$2" "SELECT format('%I.%I', table_schema, table_name),
      (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I.%I',
        table_schema, table_name), false, true, '')))[1]::text
    FROM information_schema.tables
    WHERE table_type = 'BASE TABLE' AND table_schema NOT IN ('pg_catalog', 'information_schema')
    ORDER BY 1"
}

docker run -d --name "$OLD_CONTAINER" --network none \
  -e POSTGRES_USER="$DB_USER" -e POSTGRES_PASSWORD="$DB_USER" \
  -v "$DATA:/var/lib/postgresql" "postgres:$OLD" >/dev/null
wait_ready "$OLD_CONTAINER"

databases="$(sql "$OLD_CONTAINER" postgres "SELECT datname FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres' ORDER BY 1")"
[[ -n "$databases" ]] || die "no database found in the PostgreSQL $OLD data"

DUMPS="$INSTALL_DIR/appdata/backups/castrarium/postgres-$OLD-to-$NEW-$(date +%Y.%m.%d_%H.%M.%S)"
(umask 077 && mkdir -p "$DUMPS")
while IFS= read -r db; do
  say "backing up database $db to $DUMPS"
  (umask 077 && docker exec "$OLD_CONTAINER" pg_dump -U "$DB_USER" -Fc -d "$db" >"$DUMPS/$db.dump")
done <<<"$databases"

# --- Restore into the new version --------------------------------------
mkdir -p "$STAGE"
docker run -d --name "$NEW_CONTAINER" --network none \
  -e POSTGRES_USER="$DB_USER" -e POSTGRES_PASSWORD="$DB_USER" -e POSTGRES_DB="$DB_USER" \
  -v "$STAGE:/var/lib/postgresql" "postgres:$NEW" >/dev/null
wait_ready "$NEW_CONTAINER"

# The databases are read on a separate descriptor: docker exec -i reads stdin.
while IFS= read -r db <&3; do
  say "restoring database $db"
  if [[ "$db" != "$DB_USER" ]]; then
    docker exec "$NEW_CONTAINER" createdb -U "$DB_USER" "$db"
  fi
  docker exec -i "$NEW_CONTAINER" pg_restore -U "$DB_USER" -d "$db" --exit-on-error <"$DUMPS/$db.dump"

  before="$(row_counts "$OLD_CONTAINER" "$db")"
  after="$(row_counts "$NEW_CONTAINER" "$db")"
  [[ "$before" == "$after" ]] || die "row counts differ in database $db after the restore"
done 3<<<"$databases"

# A clean shutdown, then move the finished folder into place.
docker stop -t 60 "$NEW_CONTAINER" >/dev/null
docker stop -t 60 "$OLD_CONTAINER" >/dev/null
# A new-major container that was refused may have left an empty folder behind.
rm -rf "${DATA:?}/${NEW:?}"
printf '%s %s\n' "$OLD" "$(cluster_state "$OLD")" >"$STAGE/$NEW/.upgraded-from"
mv "$STAGE/$NEW" "$DATA/$NEW"
finished=true

say "done. PostgreSQL $NEW data is in $DATA/$NEW."
say "The old data is still in $DATA/$OLD; delete it once you are happy with the upgrade."
