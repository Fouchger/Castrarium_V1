# Castrarium architecture

> This describes the code as it is. Where it is going: [target architecture](design/target-architecture.md).

Describes the code on `dev` as reviewed in December 2026
([#284](https://github.com/Fouchger/Castrarium/issues/284)). The media pipeline
has its own documents in [flowdiagrams](flowdiagrams/README.md).

## Components

```mermaid
flowchart LR
  B[Browser] --> G
  subgraph app [app container]
    G[Go server :5055] -->|non-API requests| N[Next.js standalone :3000]
  end
  G --> P[(Postgres)]
  G --> R[(Redis / asynq)]
  G --> C[cfsolver]
  G --> S[socket-proxy] --> D[Docker]
  G --> Q[qBittorrent, behind Gluetun]
  G --> X[Plex, Jellyfin, Emby, TMDB, TVDB, OMDb, indexers, notification services]
```

| Service | Role |
|---|---|
| `app` | Go API plus the Next.js child process. Published on host port 5056. |
| `postgres` | All persistent application data. |
| `redis` | Queue for search jobs. |
| `cfsolver` | Python sidecar (`cfsolver-py/`) that gets indexer pages past Cloudflare. |
| `socket-proxy` | Restricted Docker API, used for container status and control. |
| `gluetun`, `qbittorrent` | Optional `downloaders` profile: VPN and torrent client. |

`docker-compose.yml` builds from source; `docker-compose.release.yml` is what
`install.sh` deploys and now matches it service-for-service ([#291](https://github.com/Fouchger/Castrarium/issues/291) fixed the missing Redis);
`docker-compose.dev.yml` supports local development.
`docker-compose.override.yml` is generated at runtime from Folders
settings. The `app` service also mounts the host's `/mnt` and `/srv` read-only under
`/hostfs`, only so Folders can browse for a host path
([#300](https://github.com/Fouchger/Castrarium/issues/300)).

## Backend

Entry point `cmd/server/main.go`. Startup order: config, application log,
Postgres, migrations, default discover sliders, compose override, Docker Hub
login, job queue, scheduled jobs, Next.js child (skipped when `NEXT_DEV_URL`
is set), HTTP server.

`internal/httpapi` holds the chi router (`server.go`, the route list of
record) and handlers. Everything under `/api/v1` is served by Go; all other
paths are proxied to Next.js, except `/imageproxy/{tmdb|tvdb}/...`, which Go
serves itself when "Enable Image Caching" is on. It streams the artwork and,
unlike Seerr, keeps no copy on disk.

Password recovery (`POST /api/v1/auth/reset-password`, then
`.../reset-password/{guid}`) is for local accounts, and sends mail only when
the Application URL and email notifications are set up.

| Package | Responsibility |
|---|---|
| `auth` | Sessions, API key, permission middleware |
| `db` | SQL (pgx) and embedded migrations |
| `models` | Shared types, permissions, quality ranking |
| `settingsapi`, `dotenv`, `downloaders` | Settings in the database and in `.env` |
| `tmdb`, `tvdb`, `ratings` | Metadata |
| `plexapi`, `plexsync` | Plex client, library scan, targeted refresh |
| `jellyfinapi`, `jellyfinsync`, `embyapi`, `embysync` | Jellyfin and Emby clients, library scan, targeted refresh |
| `indexers`, `cardigann`, `cfsolver` | Torznab/Newznab and YAML tracker search |
| `autosearch`, `jobqueue`, `jobs` | Release selection, queue, scheduler |
| `qbittorrent`, `mediaimport` | Downloads and placing files in root folders |
| `blocklist`, `notifications`, `cache`, `applog` | Supporting services |
| `redact`, `ratelimit` | URL credentials kept out of logs and errors; sign-in limits |
| `dockerctl`, `githubrepo`, `version`, `nextjs`, `config` | Runtime management |

### Scheduled jobs

| Job | Interval |
|---|---|
| Plex library scan | 6 hours |
| Movie and episode download monitors | 2 minutes |
| Movie and series automatic search (missing items and cutoff upgrades) | 1 hour |
| Series refresh (new episodes of monitored series) | 12 hours |

These are some of the jobs, with their built-in intervals. When each last ran is kept in the `schedule` table
(`internal/core/sched`), so a restart does not postpone it: a job which fell due while the app was stopped runs
within two minutes of the next start. A job seen for the first time waits one interval. An administrator can give a
job a six-field cron schedule with `POST /api/v1/settings/jobs/{jobId}/schedule` (`{"schedule": "0 0 3 * * *"}`,
empty to reset), at most once a minute.

`internal/core` holds the download pipeline being built by the [pipeline design](design/download-pipeline.md); it
never imports `internal/httpapi`.

### Authentication

`auth.WithUser` accepts an `X-API-Key` header (the `API_KEY` environment value
or the stored key; acts as user 1 unless `X-API-User` is given) or the
`castrarium.sid` session cookie (30 days, rolling). Routes add permission
middleware: signed in, `MANAGE_USERS`, `MANAGE_BLOCKLIST`/`VIEW_BLOCKLIST`, or
`ADMIN` (settings, library changes, search and grab, indexers). The catalogue
(movie, series, person, search and discover) needs a signed-in user. Email
addresses are shown only to the user themself and `MANAGE_USERS`. The first
admin is created by the setup wizard with a Plex, Jellyfin or Emby sign-in.

Sign-in methods, new Plex sign-ins and default permissions are set in
Settings > Users. Sign-in and password reset attempts are limited per
connecting address (behind a reverse proxy, that is the proxy's). The session
cookie is marked Secure on HTTPS requests, including ones a proxy reports with
`X-Forwarded-Proto`. A password change ends the user's other sessions; a
password reset ends all of them.

### Networks and ports

The app is published on 5056. The Gluetun control server (8000) and
qBittorrent WebUI (8080) listen on `127.0.0.1` unless `CASTRARIUM_CONTROL_BIND`
says otherwise. The app also serves qBittorrent's WebUI at
`/qbittorrent/`, to admins only, which is where Open WebUI goes. `socket-proxy` is on its own internal network, shared only with
the app.

### Configuration

Environment: `PORT` (5055), `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`,
`DB_NAME`, `DB_SSL_MODE`, `REDIS_ADDR`, `CFSOLVER_URL`, `DOCKER_HOST`,
`API_KEY`, `OMDB_API_KEY`, `TZ`, `NEXT_DEV_URL`, `COMPOSE_PROJECT_DIR`,
`COMPOSE_PROJECT_NAME`, `CASTRARIUM_HOST_DIR`, `CASTRARIUM_CONTROL_BIND`
(Compose only). When `API_KEY` is set it is the API key, and it cannot be
regenerated in Settings. Application settings are one
JSON row in the `settings` table; Gluetun, qBittorrent and Docker Hub settings
are written to `.env`.

## Frontend

Next.js 16 Pages Router, React 19, TypeScript (`strict`), Tailwind 3, in
`web/`. Built as a standalone server.

- `src/pages`: thin route wrappers that call `useRouteGuard`
- `src/components/<Feature>`: UI; shared parts in `Common/`
- `src/context`, `src/hooks`, `src/utils`, `src/i18n/locale`
- `shared-server/`: types and constants, imported as `@server/*`

`_app.getInitialProps` loads public settings and the current user, redirects
to `/setup` or `/login`, and loads messages. Data is read with SWR (keyed by
URL) and changed with axios followed by `mutate`. API JSON is camelCase;
errors are `{status, message}`; TypeScript types are maintained by hand, so
change them together with the Go structs.

It is derived from Seerr. New here: movie and series libraries, imports,
Wanted, Calendar, Activity, Indexers, downloader and Docker settings. Sidebar
groups replace Seerr's settings tabs.

A `Modal` must be wrapped in a Headless UI `Transition`, or the page crashes
when it opens. Messages added with `defineMessages` also go in
`src/i18n/locale/en.json`; nothing extracts them automatically.

## Data model

See [04-data-model](flowdiagrams/04-data-model.md).
