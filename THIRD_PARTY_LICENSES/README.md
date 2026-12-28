# Third-party provenance ledger

Each subdirectory here corresponds to one upstream project Castrarium ports or translates code
from. A `NOTICE.md` in that subdirectory records the project's license as actually verified, why
it's compatible with Castrarium's own GPL-3.0 (see [`LICENSE`](../LICENSE)), the upstream
reference the port is audited against, and a table of what's been ported from it. `LICENSES/`
holds the full text of any license that isn't GPL-3.0.

This mirrors the same provenance-ledger structure built in
[Castrarium_V2](https://github.com/Fouchger/Castrarium_V2/tree/dev/THIRD_PARTY_LICENSES), a
parallel rewrite effort, scoped down to what this repo actually uses.

## What's covered

| Project | License | Notes |
|---|---|---|
| [Seerr](seerr/NOTICE.md) | MIT | This codebase's primary upstream reference — see its NOTICE for scope. |
| [Sonarr](sonarr/NOTICE.md) | GPL-3.0 | Series library, profiles, decision rules, media management, Connect; the frontend base |
| [Radarr](radarr/NOTICE.md) | GPL-3.0 | Movie library, import, search and grab, naming, collections, Connect |
| [Prowlarr](prowlarr/NOTICE.md) | GPL-3.0 | Indexer pages and category feed ported; the older Torznab indexer code is original |
| [Jackett](jackett/NOTICE.md) | GPL-2.0-or-later | Verified; upgrades into GPL-3.0 via its own "or later" clause; the actual licensed source for Cardigann-format indexer definitions, since Prowlarr's own `Indexers` repo has no LICENSE |
| [Lidarr](lidarr/NOTICE.md) | GPL-3.0 | Verified; no integration in Castrarium today |
| [Readarr](readarr/NOTICE.md) | GPL-3.0 | Verified; **archived upstream** — UX/feature reference only, see rreading-glasses for metadata |
| [Bazarr](bazarr/NOTICE.md) | GPL-3.0 | Verified; vendored libs under `libs/` need separate checks if ever ported from |
| [autobrr](autobrr/NOTICE.md) | GPL-2.0-or-later | Behaviour model for the Grabber's IRC engine; no code copied |
| [cross-seed](cross-seed/NOTICE.md) | Apache-2.0 | Behaviour model for the Grabber's cross-seed engine; no code copied |
| [qbit_manage](qbit_manage/NOTICE.md) | MIT | Behaviour model for share limits and cleanup; no code copied |
| [Byparr](byparr/NOTICE.md) | GPL-3.0 | Verified |
| [rreading-glasses](rreading-glasses/NOTICE.md) | GPL-3.0 | Verified; the realistic books-metadata reference if that feature is ever built (Readarr's own metadata service is dead) |

| [cfsolver-py's runtime deps](cfsolver-py/NOTICE.md) | MPL-2.0 / MIT / Apache-2.0 | Not ported code — tracks the Camoucat, curl_cffi and Playwright packages the `castrarium-cfsolver` image actually bundles and redistributes; see its own NOTICE for why this one's a different category |

Lidarr, Readarr, Bazarr, Byparr and rreading-glasses are listed ahead of any port: none has code in this repo today. The cfsolver-py row is different: those dependencies are in use, just not as ported code — see its own NOTICE.

**qBittorrent** and **Gluetun** are explicitly *not* ported from: Castrarium only runs their
official Docker images (`docker-compose.yml`) and talks to their already-published HTTP APIs
(`internal/downloaders`), never copies their source. No provenance entry is needed for either.

## Rules for a port

1. A file that is a close translation or port of a specific upstream file should say so in its
   own header/doc comment, naming the upstream project and (where practical) the specific
   upstream file it's based on — the convention this codebase already uses throughout
   (`// X mirrors upstream's Y`), not a new one introduced by this ledger.
2. A specific, well-defined, individually-tracked port (lifting one function, one API shape, one
   component wholesale on a given date) gets a dated row in the relevant project's `NOTICE.md`.
3. Castrarium replicates each source application's behaviour 100% (see
   [`CLAUDE.md`](../CLAUDE.md)) — this makes the Seerr translation continuous and codebase-wide
   rather than a one-time batch, so Seerr's `NOTICE.md` documents representative examples rather
   than attempting to enumerate every file that has ever mirrored an upstream shape; the
   per-file comment convention above is the actual, current source of truth for any one file.
4. Copyleft obligations are inherited: the combined work stays GPL-3.0. A permissively-licensed
   (MIT) upstream project folds in without issue; don't relicense GPL-licensed upstream code
   into something more permissive.
