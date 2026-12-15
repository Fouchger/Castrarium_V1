# deploy/docker

Dockerfile for the Castrarium binary, plus docker-compose.yml wiring Castrarium together with Postgres, Redis, and the externally-run, unmodified Gluetun and qBittorrent images. See /THIRD_PARTY_LICENSES/gluetun and /THIRD_PARTY_LICENSES/qbittorrent for the integration boundary — Castrarium never builds a custom image derived from theirs.

`docker-compose.dev.yml` is local-dev-only: Postgres + Redis for `go run ./cmd/castrarium` against.

**Naming hazard, read before touching this file:** this machine also runs an unrelated project
under the Docker Compose project name `castrarium-dev` (a different repository entirely). This
compose file's project name is deliberately `castrarium-platform-dev` — never rename it (or its
services/containers) back to anything starting with plain `castrarium-dev`. Doing so makes Docker
Compose treat this file's services as part of *that* project, and `docker compose up` will
recreate (stop and replace) its live containers. This happened once already; recovery was
possible only because its data lived in a separately-named volume that survived the container
replacement. Always bring this stack up with its own project name intact, e.g. from this
directory: `docker compose -f docker-compose.dev.yml up -d` (the `name:` field in the file
already pins it — don't override it with `-p castrarium-dev`).
