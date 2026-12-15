# deploy/docker

`Dockerfile` builds Castrarium's production image: a multi-stage build (frontend assets ->
Go binary -> minimal Alpine runtime, no build toolchain in the final layer). `docker-compose.yml`
is the production deployment profile: Castrarium + Postgres + Redis + the externally-run,
unmodified Gluetun and qBittorrent images. See `/THIRD_PARTY_LICENSES/gluetun` and
`/qbittorrent` for the integration boundary — Castrarium never builds a custom image derived
from theirs.

`docker-compose.dev.yml` is a **separate, local-dev-only** file: just Postgres + Redis, for
`go run ./cmd/castrarium` against while developing. Don't confuse the two.

## Running the production profile

```powershell
cd deploy/docker
copy .env.example .env   # then edit .env with your real values
docker compose up -d
```

Castrarium runs its own Postgres migrations at startup — nothing extra to do for that. The
`castrarium` service's health check hits its own `/healthz`, which itself checks Postgres and
Redis connectivity.

To build the image on its own (e.g. to inspect it, or push it somewhere):

```powershell
docker build -f deploy/docker/Dockerfile -t castrarium:local .
```

(run from the repository root — the Dockerfile's build context is the whole repo, since it needs
both `web/` and the Go source).

## Naming hazard, read before touching `docker-compose.dev.yml`

This machine also runs an unrelated project under the Docker Compose project name
`castrarium-dev` (a different repository entirely). `docker-compose.dev.yml`'s project name is
deliberately `castrarium-platform-dev` — never rename it (or its services/containers) back to
anything starting with plain `castrarium-dev`. Doing so makes Docker Compose treat this file's
services as part of *that* project, and `docker compose up` will recreate (stop and replace) its
live containers. This happened once already; recovery was possible only because its data lived
in a separately-named volume that survived the container replacement. Always bring that stack up
with its own project name intact, e.g. from this directory: `docker compose -f
docker-compose.dev.yml up -d` (the `name:` field in the file already pins it — don't override it
with `-p castrarium-dev`).

This production profile's own project name (`castrarium`, set via this file's own `name:` field)
doesn't collide with that unrelated project either way, but keep the same discipline: don't
override it with `-p` to something else.
