# Castrarium

Castrarium is a single, unified media acquisition and management service — one Go application,
one PostgreSQL database, one Redis cache, replacing the need to run a separate Radarr, Sonarr,
Lidarr, Prowlarr, Bazarr and Overseerr/Jellyseerr/Seerr instance.

> **Status:** early planning/scaffolding stage. Core domains are stubbed out; nothing is
> functional yet. See [`AGENTS.md`](AGENTS.md) for the repository layout and contribution
> conventions, and [`NOTICE.md`](NOTICE.md) for the full attribution story.

## What it does (target feature set)

| Domain | Replaces | Status |
|---|---|---|
| Indexer management (Torznab/Newznab) | Prowlarr | planned |
| Movie library management | Radarr | planned |
| TV series library management | Sonarr | planned |
| Music library management | Lidarr | planned |
| Subtitle management | Bazarr | planned |
| Media request portal | Overseerr / Jellyseerr / Seerr | planned |
| Download orchestration | — | planned (integrates with qBittorrent) |
| VPN-routed downloading | — | planned (integrates with Gluetun) |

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
curl http://localhost:8080/healthz
```

There is no domain functionality yet (see [Project 8](https://github.com/users/Fouchger/projects/8)
for what's planned) — this is just the platform plumbing (`internal/config`, `internal/db`,
`internal/cache`, `internal/server`) every domain builds on.
