# NOTICE

Castrarium is licensed under the GNU General Public License v3.0 — see [`LICENSE`](LICENSE).

Castrarium unifies functionality found in several existing, independently-maintained
applications into a single Go service. It gives credit to each of them below. Full detail,
copyright holders, and the exact nature of each integration (ported code vs. API-only vs.
unmodified Docker image) live in [`THIRD_PARTY_LICENSES/`](THIRD_PARTY_LICENSES/), one
`NOTICE.md` per project. This file is the short index; that directory is authoritative.

## Applications Castrarium draws on

| Domain | Inspired by / ported from | License | Detail |
|---|---|---|---|
| Movies | [Radarr](https://github.com/Radarr/Radarr) | GPL-3.0 | [THIRD_PARTY_LICENSES/radarr](THIRD_PARTY_LICENSES/radarr/NOTICE.md) |
| TV series | [Sonarr](https://github.com/Sonarr/Sonarr) | GPL-3.0 | [THIRD_PARTY_LICENSES/sonarr](THIRD_PARTY_LICENSES/sonarr/NOTICE.md) |
| Music | [Lidarr](https://github.com/Lidarr/Lidarr) | GPL-3.0 | [THIRD_PARTY_LICENSES/lidarr](THIRD_PARTY_LICENSES/lidarr/NOTICE.md) |
| Indexer management | [Prowlarr](https://github.com/Prowlarr/Prowlarr) | GPL-3.0 | [THIRD_PARTY_LICENSES/prowlarr](THIRD_PARTY_LICENSES/prowlarr/NOTICE.md) |
| Subtitles | [Bazarr](https://github.com/morpheus65535/bazarr) | GPL-3.0 | [THIRD_PARTY_LICENSES/bazarr](THIRD_PARTY_LICENSES/bazarr/NOTICE.md) |
| Media requests | [Overseerr](https://github.com/sct/overseerr) / [Jellyseerr](https://github.com/Fallenbagel/jellyseerr) / [Seerr](https://github.com/seerr-team/seerr) | MIT | [THIRD_PARTY_LICENSES/seerr](THIRD_PARTY_LICENSES/seerr/NOTICE.md) |

## Applications Castrarium integrates with but does not modify

Castrarium does not copy, fork, or alter the source or binaries of the following — it runs their
official, unmodified Docker images and talks to them only through the APIs/config surfaces they
publish for third-party clients:

| Project | License | Detail |
|---|---|---|
| [qBittorrent](https://github.com/qbittorrent/qBittorrent) | GPL-2.0-or-later (source) / GPL-3.0-or-later (binary distribution) | [THIRD_PARTY_LICENSES/qbittorrent](THIRD_PARTY_LICENSES/qbittorrent/NOTICE.md) |
| [Gluetun](https://github.com/qdm12/gluetun) | MIT | [THIRD_PARTY_LICENSES/gluetun](THIRD_PARTY_LICENSES/gluetun/NOTICE.md) |

## Projects reviewed and not used

A project Castrarium's attribution process looked at closely enough to reach a real licensing
decision about, but doesn't draw on or integrate with at all:

| Project | License | Why not | Detail |
|---|---|---|---|
| [Jackett](https://github.com/Jackett/Jackett) | GPL-2.0 (version 2 only) | Surfaced as the true origin of Prowlarr's indexer definitions catalog (#184); GPL-2.0-only code isn't compatible for inclusion in Castrarium's GPL-3.0 codebase | [THIRD_PARTY_LICENSES/jackett](THIRD_PARTY_LICENSES/jackett/NOTICE.md) |

## Infrastructure

Castrarium is built with [Go](https://go.dev/) (BSD-3-Clause), [PostgreSQL](https://www.postgresql.org/)
(PostgreSQL License), and [Redis](https://redis.io/) (RSALv2/SSPLv1 or the last BSD-licensed
release, depending on the version deployed — pin and verify before relying on this for a
redistributed build). These are used as unmodified upstream dependencies/services, not ported
from.

## Data and API attribution obligations (separate from code licensing)

Using a third party's hosted API/data under its own terms of use is a different obligation from
porting its source code — it applies to Castrarium whether or not any code was ever ported from
that provider, and it attaches to data/API usage, not to a GPL-3.0/MIT derivative-work question.
Track these here, distinct from the ported-code ledger in `THIRD_PARTY_LICENSES/`.

### The Movie Database (TMDB)

Castrarium's `internal/metadata` package calls [TMDB's v3 API](https://www.themoviedb.org/documentation/api)
for search (see [issue #19](https://github.com/Fouchger/Castrarium/issues/19)) using Castrarium's
own registered API key (`CASTRARIUM_TMDB_API_KEY`), never TMDB content bundled or redistributed —
this is a live API-usage relationship, governed by
[TMDB's API Terms of Use](https://www.themoviedb.org/api-terms-of-use) (Section 3, "Attribution";
agreement last updated 2023-10-20), not a code-porting one.

That section requires, verbatim:

> This [website, program, service, application, product] uses TMDB and the TMDB APIs but is not
> endorsed, certified, or otherwise approved by TMDB.

(The bracketed placeholder is filled with the describing noun — Castrarium uses "product".)

placed **prominently in or on the application**, plus:

> You must use the TMDB logo to identify Your use of TMDB, the TMDB APIs, or TMDB Content.

with the logo kept less prominent than Castrarium's own mark and never implying TMDB's
endorsement. Official logo files (5 SVG variants) and brand colors are published at
[themoviedb.org/about/logos-attribution](https://www.themoviedb.org/about/logos-attribution).

**Current status (tracked in [issue #20](https://github.com/Fouchger/Castrarium/issues/20)):**
Castrarium has no user-facing UI yet (`web/` is a placeholder) — so "prominently in or on the
application" cannot yet be satisfied in the only sense that matters, something a user actually
sees. What exists today is backend-only: the exact required notice text is a Go constant,
`metadata.TMDBAttributionNotice`, and is included as the `attribution` field on every
`GET /search` response (`internal/metadata/tmdb.go`, `internal/metadata/search.go`), so the data
and the notice that must accompany it travel together from the first API consumer onward. The
TMDB logo requirement is **not yet satisfied at all** — it needs an actual rendered surface to
display a logo in, which doesn't exist yet. Issue #20 stays open (not closed by this work) until
a UI exists that renders this notice and the TMDB logo somewhere a user actually sees, per the
terms above. Any future metadata provider with its own attribution terms (e.g. TheTVDB,
MusicBrainz) should get its own subsection here, following this same pattern, when it's added.

## Keeping this notice current

Every time code is ported or adapted from one of the GPL-3.0/MIT projects above into a Castrarium
source file, that file must carry an attribution header (format defined in
[`AGENTS.md`](AGENTS.md)) and the relevant `THIRD_PARTY_LICENSES/<project>/NOTICE.md` must be
updated to list it. This file and that directory must never fall out of sync with what the code
actually does.
