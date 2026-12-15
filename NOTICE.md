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

## Infrastructure

Castrarium is built with [Go](https://go.dev/) (BSD-3-Clause), [PostgreSQL](https://www.postgresql.org/)
(PostgreSQL License), and [Redis](https://redis.io/) (RSALv2/SSPLv1 or the last BSD-licensed
release, depending on the version deployed — pin and verify before relying on this for a
redistributed build). These are used as unmodified upstream dependencies/services, not ported
from.

## Keeping this notice current

Every time code is ported or adapted from one of the GPL-3.0/MIT projects above into a Castrarium
source file, that file must carry an attribution header (format defined in
[`AGENTS.md`](AGENTS.md)) and the relevant `THIRD_PARTY_LICENSES/<project>/NOTICE.md` must be
updated to list it. This file and that directory must never fall out of sync with what the code
actually does.
