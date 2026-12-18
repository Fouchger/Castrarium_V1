# FlareSolverr

- **Upstream:** https://github.com/FlareSolverr/FlareSolverr
- **License:** MIT License — full text at [`../MIT.txt`](../MIT.txt)
- **Copyright:** FlareSolverr and its contributors (see the upstream repository's own `LICENSE`
  file for the authoritative copyright holders)

## How Castrarium uses this project

Castrarium does **not** copy, modify, or redistribute any FlareSolverr source or binary. Users run
the official, unmodified FlareSolverr Docker image (`ghcr.io/flaresolverr/flaresolverr`)
themselves, optionally orchestrated by Castrarium's generated `docker-compose` configuration (see
`deploy/docker/`). Castrarium's indexer engine (`internal/indexers/challengesolver/`) talks to
that container exclusively through FlareSolverr's own documented `/v1` HTTP API (POST a
`request.get`/`request.post` command with a target URL, get back the solved page's HTML, status,
and cookies) -- the same integration point FlareSolverr publishes for any third-party caller.

`internal/indexers/challengesolver` is a single Go client, not a FlareSolverr-specific one: it
also works unmodified against ByParr (see [`../byparr/NOTICE.md`](../byparr/NOTICE.md)), which
implements the identical `/v1` request/response shape as a deliberate drop-in replacement. Nothing
in that client is FlareSolverr-specific code; it is this engine's own, independently-written
client for the shared API both projects publish.

Because no FlareSolverr source is incorporated into Castrarium, MIT's (minimal) obligations are
satisfied by this NOTICE crediting the project and preserving its license text in this directory.

## Docker image usage

Castrarium's `deploy/docker/docker-compose.yml` has an optional, commented-out service block for
the official FlareSolverr container image, by tag, unmodified -- the same pattern as the Gluetun/
qBittorrent blocks already in that file. Castrarium does not fork, rebuild, or alter that image; it
only calls its `/v1` API.
