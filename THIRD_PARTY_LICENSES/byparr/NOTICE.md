# ByParr

- **Upstream:** https://github.com/ThePhaseless/Byparr
- **License:** GPL-3.0 — full text at [`../GPL-3.0.txt`](../GPL-3.0.txt)
- **Copyright:** ThePhaseless and ByParr contributors (see the upstream repository's own `LICENSE`
  file for the authoritative copyright holders)

## How Castrarium uses this project

Castrarium does **not** copy, modify, or redistribute any ByParr source or binary. Users run the
official, unmodified ByParr Docker image themselves, optionally orchestrated by Castrarium's
generated `docker-compose` configuration (see `deploy/docker/`), as a drop-in alternative to
FlareSolverr (see [`../flaresolverr/NOTICE.md`](../flaresolverr/NOTICE.md)) for the same role:
solving a Cloudflare-style JS challenge on behalf of an indexer whose site requires it. ByParr
implements the identical `/v1` HTTP API FlareSolverr publishes (by its own stated design goal of
being a drop-in replacement, including defaulting to FlareSolverr's own port, 8191), so
Castrarium's single `internal/indexers/challengesolver/` client works against either one
unmodified -- there is no ByParr-specific code in Castrarium at all, only this one client speaking
the API both projects share.

Because no ByParr source is incorporated into Castrarium, this NOTICE and the preserved GPL-3.0
license text in this directory are what GPL-3.0 requires here; GPL-3.0's *conveying* obligations
(source availability, etc.) apply only to code that is itself a derivative work of ByParr, which
none of Castrarium's code is.

## Docker image usage

Castrarium's `deploy/docker/docker-compose.yml` has an optional, commented-out service block for
the official ByParr container image, by tag, unmodified, as an alternative to the FlareSolverr
block in the same file -- a user runs one or the other, never both. Castrarium does not fork,
rebuild, or alter that image; it only calls its `/v1` API.
