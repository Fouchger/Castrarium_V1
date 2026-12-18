# .test_castrarium -- permanent local test/staging stack

A standing environment to actually run Castrarium -- the same containers production uses
(Postgres, Redis, Gluetun, qBittorrent, pinned to the exact versions
`deploy/docker/docker-compose.yml` runs) -- so a branch can be exercised end-to-end before it's
merged and released, rather than guessing from unit tests alone. This is **not**
`deploy/docker/docker-compose.dev.yml` (that's just Postgres+Redis for `go run ./cmd/castrarium`
against) and it is not production's own compose file; it's a third profile, self-contained in
this directory.

## Why its own directory, project name, and ports

This machine already runs an unrelated project under the Docker Compose project name
`castrarium-dev` (see `deploy/docker/README.md`'s "Naming hazard" section -- that collision has
already happened once). This stack is named `castrarium-test`, with container names
`castrarium-test-*` and its own ports (6950 HTTP, 8091 qBittorrent WebUI, 5434 Postgres, 6381
Redis, all distinct from production's 6949/8090 defaults) specifically so it can run **at the
same time** as production or the dev-only Postgres/Redis stack without touching either. Never
rename this project to start with `castrarium-dev`.

Everything this stack owns -- `appdata/`, `downloads/`, the real `.env` -- lives under this
directory, not under the repo's top-level `appdata/` (which belongs to
`docker-compose.dev.yml`/production). Only this file, `docker-compose.yml` and `.env.example`
are committed; `appdata/`, `downloads/` and `.env` are gitignored.

## Running it (from WSL, where this machine's Docker runtime actually lives)

```bash
cd .test_castrarium
cp .env.example .env   # first time only -- fill in POSTGRES_PASSWORD, CASTRARIUM_TMDB_API_KEY, VPN_SERVICE_PROVIDER
docker compose build
docker compose up -d
```

Open `http://localhost:6950` (or whatever `CASTRARIUM_HTTP_PORT` you set) once the `castrarium`
service reports healthy.

## Testing a branch before it ships

```bash
git checkout <branch>          # or: git worktree add ../castrarium-test-wt <branch>
cd .test_castrarium
docker compose build castrarium
docker compose up -d castrarium
```

The other services (Postgres/Redis/Gluetun/qBittorrent) don't need rebuilding -- only
`castrarium` is built from source here.

## Tearing down / resetting

```bash
docker compose down            # stop containers, keep appdata/
docker compose down -v         # also drop anonymous volumes (appdata/ itself is a bind mount and
                                # is untouched either way -- rm -rf appdata/<service> to actually
                                # wipe a service's data)
```
