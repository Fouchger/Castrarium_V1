# Castrarium

Castrarium is a single, unified media acquisition and management service — one Go application,
one PostgreSQL database, one Redis cache, replacing the need to run a separate Radarr, Sonarr,
Lidarr, Prowlarr, Bazarr and Overseerr/Jellyseerr/Seerr instance.

> **Status:** v0.1.6 — an early, testing-focused release. The request-portal domain (sign in,
> search, request, issue reporting, watchlist sync, external Radarr/Sonarr integration) is
> functional end-to-end; several domains are still planned (see the table below and
> [`CHANGELOG.md`](CHANGELOG.md) for exactly what shipped). See [`AGENTS.md`](AGENTS.md) for the
> repository layout and contribution conventions, and [`NOTICE.md`](NOTICE.md) for the full
> attribution story.

## Try it

**Requirements:** a Linux host (the primary target — anything Docker's own install script
supports: Ubuntu, Debian, Fedora, RHEL/CentOS/Rocky, Raspberry Pi/arm64, and more) or Windows/macOS
with Docker Desktop. No other prerequisites — the installer below gets Docker itself if it's
missing.

```bash
mkdir castrarium && cd castrarium
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh)"
```

This checks for Docker + Compose (offering to install them via Docker's own official script if
missing), fetches `docker-compose.yml`, and walks you through a few guided screens to build `.env`
(auto-generates the database password, prompts for your TMDB API key, and lets you pick your VPN
provider from a menu) rather than leaving you to hand-edit it. (Run with `sudo` up front, not
piped into `bash` — that way the script's own
install/start prompts can actually read your answer; see `deploy/docker/README.md` if you'd rather
not use `sudo`.) See
[`deploy/docker/README.md`](deploy/docker/README.md) for what each `.env` value does, the Windows
PowerShell equivalent, and first-run details (the very first account becomes the admin, whether
via Plex, a Jellyfin admin account, or a local email/password account created directly).

## What it does (target feature set)

| Domain | Replaces | Status |
|---|---|---|
| Media request portal | Overseerr / Jellyseerr / Seerr | **shipped (v0.1.0)** |
| External Radarr/Sonarr integration | — (talks to your own instances) | **shipped (v0.1.0)** |
| Indexer management (Torznab/Newznab) | Prowlarr | planned, deferred past v1 |
| Movie library management | Radarr | planned, deferred past v1 |
| TV series library management | Sonarr | planned, deferred past v1 |
| Music library management | Lidarr | planned, deferred past v1 |
| Subtitle management | Bazarr | planned, deferred past v1 |
| Download orchestration | — | planned, deferred past v1 (integrates with qBittorrent) |
| VPN-routed downloading | — | planned, deferred past v1 (integrates with Gluetun) |

See [`docs/project-board.md`](docs/project-board.md)'s "V1 scope" section for why the request
portal shipped first and the rest is deferred.

## Architecture at a glance

- **Language:** Go
- **Database:** PostgreSQL
- **Cache / queues / pub-sub:** Redis
- **Download client:** an externally-run, unmodified **qBittorrent** container, controlled
  through its WebUI API. Castrarium can generate and manage its `docker-compose` configuration,
  but never copies or modifies its source or image.
- **VPN:** an externally-run, unmodified **Gluetun** container, controlled through its control
  server API. Same integration boundary as qBittorrent — config generation and API calls only.

See [`AGENTS.md`](AGENTS.md) for the full directory layout and the conventions a contributor (or
an AI coding agent) is expected to follow in this repo,
[`docs/architecture.md`](docs/architecture.md) for a deeper design write-up as it develops, and
[`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md) for how branches,
pull requests, and releases flow between `feature/*`, `dev`, and `main`, and
[`docs/project-board.md`](docs/project-board.md) for how work is tracked on the
[project board](https://github.com/users/Fouchger/projects/8).

## License

Castrarium is licensed under the **GNU General Public License v3.0** — see [`LICENSE`](LICENSE).

Castrarium is heavily inspired by, and in places ports logic from, several existing open-source
projects. Every one of them is credited, with its license and the exact nature of the integration
(ported code, API-only, or unmodified Docker image), in [`NOTICE.md`](NOTICE.md) and
[`THIRD_PARTY_LICENSES/`](THIRD_PARTY_LICENSES/). Please read that before assuming any upstream
project's code, trademarks, or branding can be reused beyond what those files describe.

## Development

Prerequisites: Go 1.27+, Docker with Compose.

```
# 1. Start Postgres + Redis for local development (non-default ports -- see the comment in
#    deploy/docker/docker-compose.dev.yml for why).
docker compose -f deploy/docker/docker-compose.dev.yml up -d

# 2. Build and run the server. It loads config from env vars (see internal/config), connecting
#    to the compose stack above by default, and runs migrations automatically on startup.
go build -o bin/castrarium ./cmd/castrarium
./bin/castrarium

# 3. Confirm it's actually up and talking to both dependencies:
curl http://localhost:6949/healthz
```

The web UI (`web/`) needs a separate build step (`npm install && npm run build` inside `web/`)
before `go build` embeds real assets instead of the committed placeholder — see
[`web/README.md`](web/README.md). See [Project 8](https://github.com/users/Fouchger/projects/8)
for what's planned beyond this release, and [`CHANGELOG.md`](CHANGELOG.md) for what's already
shipped.
