# Castrarium test suite

Three layers. `.github/workflows/test.yml` runs the first (go vet + unit
tests) and a frontend typecheck (`next build`, which type-checks the whole
project). `docker.yml` calls it on every PR and push to dev/main, then boots
the release compose stack from the built images and calls the app and grabber
health endpoints and the web UI. No image is pushed or released unless all of that passes
([#560](https://github.com/Fouchger/Castrarium/issues/560)).
The other two layers need Docker-in-Docker and/or real credentials and stay a
run-by-hand step before opening a PR.

| Layer | Command | Needs | Touches real data? | In CI? |
|---|---|---|---|---|
| Go vet + unit tests | `./test/unit.sh` | Docker | No | Yes |
| API + UI on a throwaway stack | `./test/api/run_isolated.sh` / `run_isolated.sh ui` | Docker, internet (TMDB) | No | No |
| API + UI against a running instance | `./test/api/run_all.sh`, `test/ui` | an instance and admin credentials | Yes, see below | No |

Use the first two for development. They run from Git Bash on Windows or any
Linux shell; no local Go or Node is needed.

## Unit tests

`unit.sh` runs `go vet ./...` and `go test -race -cover ./...` in a
`golang:1.23-alpine` container, with a throwaway Postgres for the database
tests (`TEST_DATABASE_URL`; they empty the tables, so never point it at real
data). Tests live beside the code as `*_test.go`.
`internal/httpapi` uses `syscall.Statfs`, so it only builds on Linux.

Coverage is thin (baseline, December 2026): autosearch 28%, cardigann 57%,
dockerctl 21%, mediaimport 63%, models 15%, plexapi 4%, httpapi under 1%,
everything else 0%. The frontend has no lint or test script, but CI's
`next build` step does type-check it. Add a test with each bug fix; the
most valuable missing ones are quality parsing, release title matching,
import file handling and the router's
permission matrix.

## Isolated stack

`api/run_isolated.sh` builds the image, starts app, Postgres and Redis on
their own Docker network, seeds an admin, runs a suite and removes it all.
The app has no Docker socket, so Gluetun and qBittorrent actions cannot reach
real containers. With `ui` it seeds a login session and runs the Playwright
specs in the official Playwright container. It never enables destructive mode.

Baseline: API 152 passed, 0 failed, 6 skipped; UI 125 passed.

The UI run can fail on `/settings/about` when GitHub rate-limits the release
lookup. That is a real app bug ([#292](https://github.com/Fouchger/Castrarium/issues/292)).

## PostgreSQL major upgrade

`sudo bash test/upgrade_postgres_test.sh` runs `scripts/upgrade-postgres.sh` against real `postgres:18` and
`postgres:19` containers: success, a second run, a downgrade and a failed restore. It needs Linux, root and Docker.
CI runs it in the `postgres major upgrade` job.

## API suite against a running instance

Requires `bash` and `curl` (JSON is read with `grep`).

```bash
export CASTRARIUM_BASE_URL=http://host:5056       # no trailing slash
export CASTRARIUM_API_KEY=...                     # Settings > General > API Key
./test/api/run_all.sh
```

Exits non-zero on any failure. Evidence (response bodies, `results.tsv`,
`summary.txt`) goes to `test/evidence/api-<timestamp>/`, which is gitignored.
Password, key and token fields are redacted, but logs and settings can still
hold private data, so treat the folder as sensitive.

### What it changes

It creates and removes its own user, indexer, watchlist entry, request,
blocklist entry, movie and series. If one of those titles already exists
(Big Buck Bunny, Sintel, Pioneer One) it is left alone and the dependent
steps are skipped. Two things remain afterwards: a `/data` root folder if the
run had to create one and could not remove it, and history and log rows.
Creating a request can send notifications if any are configured.

### Destructive mode

```bash
RUN_DESTRUCTIVE_TESTS=true CASTRARIUM_CONFIRM_TARGET="$CASTRARIUM_BASE_URL" ./test/api/run_all.sh
```

Also restarts Gluetun and qBittorrent, runs Docker "Update All" (recreates
every container), runs a scheduled job, adds and removes a whole collection
on the blocklist (including entries that were there before), and sends a fake
magnet to qBittorrent. **The fake torrent is not removed**; delete
`apitest-release` in qBittorrent afterwards. Grabs are skipped unless the VPN
tunnel is healthy. Do not use it on an instance people depend on.

### Layout

```
test/
  unit.sh                  Go vet + tests in a container
  api/
    run_isolated.sh        throwaway stack, then API or UI suite
    run_all.sh             API suite against CASTRARIUM_BASE_URL
    lib.sh                 request, assertion and cleanup helpers
    modules/00..10_*.sh     health/auth, users, discover, requests+blocklist,
                           indexers, downloaders, movies, settings, series,
                           password reset, media delete and access control
  ui/                      Playwright specs, see ui/README.md
  evidence/                gitignored
```

### Not covered

Login and logout, Plex sign-in, per-user permission denials beyond
"anonymous is refused", `/status`, saving any settings form, notification
sending, filesystem and external mounts, release search, and real downloads
or imports.
