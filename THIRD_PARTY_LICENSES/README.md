# Third-Party Licenses & Attribution

Castrarium is a clean-room Go reimplementation that unifies the
functionality of several existing, independently-licensed applications
into one service. This directory is the ledger of every upstream project
Castrarium draws on: what it is, what license it publishes under, and
**exactly how Castrarium uses it** (ported/translated source code,
protocol/API compatibility only, or an unmodified third-party Docker
image run alongside Castrarium).

See [`/NOTICE.md`](../NOTICE.md) for the project-wide summary. This folder
holds the per-project detail and the full, canonical license texts.

| Project | Upstream repo | License | How Castrarium uses it |
|---|---|---|---|
| Radarr | [Radarr/Radarr](https://github.com/Radarr/Radarr) | GPL-3.0 | Logic ported/translated to Go (movie acquisition domain) — see [`radarr/NOTICE.md`](radarr/NOTICE.md) |
| Sonarr | [Sonarr/Sonarr](https://github.com/Sonarr/Sonarr) | GPL-3.0 | Logic ported/translated to Go (TV series domain) — see [`sonarr/NOTICE.md`](sonarr/NOTICE.md) |
| Lidarr | [Lidarr/Lidarr](https://github.com/Lidarr/Lidarr) | GPL-3.0 | Logic ported/translated to Go (music domain) — see [`lidarr/NOTICE.md`](lidarr/NOTICE.md) |
| Prowlarr | [Prowlarr/Prowlarr](https://github.com/Prowlarr/Prowlarr) | GPL-3.0 | Logic ported/translated to Go (indexer management domain) — see [`prowlarr/NOTICE.md`](prowlarr/NOTICE.md) |
| Bazarr | [morpheus65535/bazarr](https://github.com/morpheus65535/bazarr) | GPL-3.0 | Logic ported/translated to Go (subtitle domain) — see [`bazarr/NOTICE.md`](bazarr/NOTICE.md) |
| Overseerr / Jellyseerr / Seerr | [sct/overseerr](https://github.com/sct/overseerr), [Fallenbagel/jellyseerr](https://github.com/Fallenbagel/jellyseerr), [seerr-team/seerr](https://github.com/seerr-team/seerr) | MIT | Logic ported/translated to Go (media request domain) — see [`seerr/NOTICE.md`](seerr/NOTICE.md) |
| autobrr | [autobrr/autobrr](https://github.com/autobrr/autobrr) | GPL-2.0-or-later | Logic ported/translated to Go (real-time announce-automation domain, scope reserved by #240) — see [`autobrr/NOTICE.md`](autobrr/NOTICE.md) |
| qBittorrent | [qbittorrent/qBittorrent](https://github.com/qbittorrent/qBittorrent) | GPL-2.0-or-later (source) / GPL-3.0-or-later (binary distribution), OpenSSL exception | Unmodified official binary/Docker image run alongside Castrarium; integration is via its WebUI API only — see [`qbittorrent/NOTICE.md`](qbittorrent/NOTICE.md) |
| Gluetun | [qdm12/gluetun](https://github.com/qdm12/gluetun) | MIT | Unmodified official Docker image run alongside Castrarium; integration is via its control server API and config generation only — see [`gluetun/NOTICE.md`](gluetun/NOTICE.md) |
| Jackett | [Jackett/Jackett](https://github.com/Jackett/Jackett) | GPL-2.0 (version 2 only stated; ported here under its §9 "no version specified" fallback) | Per-site indexer definitions (login flow, search params, category mappings, parsing rules) ported/translated to Go, batch by batch — see [`jackett/NOTICE.md`](jackett/NOTICE.md) and [ADR 0003](../docs/adr/0003-jackett-definitions-ported-under-gpl2-section9.md) for the full basis |
| FlareSolverr | [FlareSolverr/FlareSolverr](https://github.com/FlareSolverr/FlareSolverr) | MIT | Unmodified official Docker image run alongside Castrarium (optional); integration is via its `/v1` challenge-solving API only — see [`flaresolverr/NOTICE.md`](flaresolverr/NOTICE.md) |
| ByParr | [ThePhaseless/Byparr](https://github.com/ThePhaseless/Byparr) | GPL-3.0 | Unmodified official Docker image run alongside Castrarium (optional, drop-in alternative to FlareSolverr); integration is via the same `/v1` API only — see [`byparr/NOTICE.md`](byparr/NOTICE.md) |

## Library dependencies (not ported code)

[`dependencies.md`](dependencies.md) is a separate ledger: Castrarium's own direct runtime
library dependencies (Go modules, npm packages) it links against/bundles but doesn't port code
from -- a first-pass manual license review, per `AGENTS.md` §7.

## Canonical license texts kept here for reference

- [`GPL-3.0.txt`](GPL-3.0.txt) — full text of the GNU General Public License v3.0, as published by the
  Free Software Foundation (https://www.gnu.org/licenses/gpl-3.0.txt). Governs Radarr, Sonarr,
  Lidarr, Prowlarr and Bazarr.
- [`MIT.txt`](MIT.txt) — the standard MIT License template. Governs Overseerr/Jellyseerr/Seerr and
  Gluetun.

## Attribution rule for ported code

Any Go file that is a translation, port, or substantial adaptation of code from one of the
GPL-3.0 or MIT projects above **must** carry a header comment naming the upstream project, the
original license, a link to the exact upstream source file/commit it was ported from, and a
pointer to that project's `NOTICE.md` in this directory. See [`/AGENTS.md`](../AGENTS.md) for the
required header format and the rest of the contribution rules this implies (license compatibility,
keeping this ledger current, etc.).

## Why GPL-3.0 for Castrarium itself

Castrarium as a whole is licensed under GPL-3.0 (see [`/LICENSE`](../LICENSE)). This matches the
license of the project it draws the most ported code from (the Radarr/Sonarr/Lidarr/Prowlarr/
Bazarr family), and GPL-3.0 is compatible with incorporating MIT-licensed code (Overseerr/
Jellyseerr/Seerr) into a combined GPL-3.0 work, provided the original MIT copyright notice is
preserved for the ported portions (done in each project's `NOTICE.md` below and in the relevant
file headers).
