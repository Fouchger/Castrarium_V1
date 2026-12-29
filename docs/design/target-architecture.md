# Design: target application

Status: **agreed** (28 December 2026) · Issue: [#729](https://github.com/Fouchger/Castrarium/issues/729) · Based on `dev` at `5b6e940`

Amended by [#777](https://github.com/Fouchger/Castrarium/issues/777) (proposed until merged): the changes are listed in
[the design index](README.md#changes-to-the-agreed-designs).

This says what Castrarium is when it is finished: which upstream application each part comes from, which module
holds it, and which container runs it. It sits above the designs for the download pipeline
([download-pipeline](download-pipeline.md)) and decision engine ([decision-engine](decision-engine.md)) from
[#728](https://github.com/Fouchger/Castrarium/issues/728), and does not repeat them.

## 1. Rules

1. **One owner per function.** Every function below has one upstream source and one module.
2. **No upstream application runs.** Their behaviour is ported into Castrarium. The five exceptions are in section 2.
3. **The library is the truth** about what we have. Requests, badges and media servers follow it (#728).
4. **Port, do not reinvent.** Each ported file names its upstream file and commit, and gets a `NOTICE.md` row.
5. Source URLs keep working.

## 2. Containers

### Third-party, unmodified

| Container | Image | Use |
|---|---|---|
| `castrarium-postgres` | `postgres:19` (dev compose moves from 18 to 19) | All persistent data, including all pipeline state |
| `castrarium-redis` | `redis:7-alpine` | Waking the worker, rate limits, cache. Losing it loses no data |
| `castrarium-socket-proxy` | `tecnativa/docker-socket-proxy` | Restricted Docker access for the controller only |
| `castrarium-gluetun` | `qmcgaw/gluetun` | VPN |
| `castrarium-qbittorrent` | `lscr.io/linuxserver/qbittorrent` | The only download client |

The image tags are those in use today (`latest` where none is given). Pinning them is recommended.

### Castrarium

| Container | Language | Runs | Does not run |
|---|---|---|---|
| `castrarium-app` | Go + Next.js | Web UI, REST API, sign-in, interactive search and grab, `release/push`; asks the controller for Docker actions | Scheduled or background work, Docker access |
| `castrarium-worker` | Go | Scheduler, RSS and automatic search, download tracking, import, renaming, disk scans, media info, media server sync, notifications, seeding limits, backups | Anything a browser calls |
| `castrarium-grabber` | Go | IRC announces, announce filters, cross-seed matching, Torznab feed. Pushes releases to the app | Grabbing, importing |
| `castrarium-scripts` | Go | Runs the user's own programs (custom and import scripts, Program actions) for app, worker and grabber | Holding any secret, or reaching the database, Redis or Docker |
| `castrarium-controller` | Go | A fixed list of actions on Castrarium's own containers, for app and worker; restarts qBittorrent when Gluetun restarts | Anything a browser calls; any caller-supplied image, mount or privilege |
| `castrarium-cfsolver` | Python | Getting indexer pages past Cloudflare | Anything else |
| `castrarium-subtitles` (optional) | Python | Subtitle provider search and download, called by the worker | Its own database or UI |

The five Go containers are built from one module. Exactly one worker runs, so there is one scheduler.

```mermaid
flowchart LR
  B[Browser] --> A[app]
  A --> P[(postgres)]
  W[worker] --> P
  A -. wake .-> R[(redis)] -.-> W
  N[grabber] -->|release/push| A
  A --> C[cfsolver]
  W --> C
  W --> S[subtitles]
  A --> X[scripts]
  W --> X
  N --> X
  A --> Q[qBittorrent in gluetun]
  W --> Q
  A --> K[controller]
  W --> K
  K --> D[socket-proxy]
```

**Where this changed the #728 design:**

- #728 first kept all core work in the app. The same `internal/core` packages are used, but the tracking, import and
  scheduling loops run in the worker.
- #728 decision D4 would have dropped Redis. State still lives only in Postgres, and Redis
  stays for the uses above.
- The worker checks the VPN through Gluetun's control server, so it needs no Docker access to do so.

**Changed by #777:** only the controller reaches Docker (#557). The proxy cannot filter what a new container may
mount, so Docker access is kept behind fixed actions. The app also makes the pre-migration database backup at
start-up; scheduled and manual backups belong to the worker. Background commands are a Postgres table.

## 3. What each part comes from

Modules marked *new* do not exist yet. `core/*` packages are those in the #728 design.

| Function | Port from | Module | Container |
|---|---|---|---|
| Discover, search, requests, issues, watchlist, quotas | Seerr | `httpapi`, `tmdb`, `db` | app |
| Users, sign-in, permissions | Seerr | `auth` | app |
| Plex, Jellyfin, Emby sign-in and library sync | Seerr | `plexapi`, `plexsync`, `jellyfin*`, `emby*` | app, worker |
| Request notifications | Seerr | `notifications` | worker |
| Movie library, collections, movie naming and matching | Radarr | `core/library`, `core/release`, `core/decision`, `naming` | app, worker |
| Series and episode library, season packs, series matching | Sonarr | the same packages | app, worker |
| Queue, tracking, import, failed downloads | Radarr and Sonarr (#728) | `core/grab`, `core/track`, `core/importer` | app, worker |
| Quality, delay and release profiles; custom formats | Radarr for movies, Sonarr for series | `models`, `core/decision` | app, worker |
| Library events (Settings > Connect) | Sonarr | `connect` | worker |
| Docker control of our own containers | Castrarium's own | *new* `controller` | controller |
| Tasks, backups, events, logs, health | Sonarr | `core/sched`, `applog`, *new* `backup` | app, worker |
| Indexer management, search, history, stats | Prowlarr | `indexers`, `indexerproxy` | app |
| Indexer site definitions | Jackett (not Prowlarr's, which have no licence) | `cardigann/catalog` | app, worker |
| Cloudflare bypass | Our own, keeping the FlareSolverr `/v1` shape. Byparr is not used | `cfsolver-py` | cfsolver |
| IRC instant grab and filters | autobrr | `grabber/irc` | grabber |
| Cross-seeding | cross-seed | `grabber` (matching), `core/track` (record) | grabber, app, worker |
| Seeding limits, cleanup | qbit_manage (rules), Radarr (safety) | `core/track` removal service | worker |
| Subtitles | Bazarr | *new* `subtitles` (settings, wanted list, history) and `subtitles-py/` (providers) | app, worker, subtitles |
| Music: artists, albums, tracks | Lidarr | *new* `core/music` | app, worker |
| Books and authors | Readarr (archived; behaviour only) | *new* `core/books` | app, worker |
| Book metadata | rreading-glasses (design), Hardcover API as source | *new* `metadata/books` | app, worker |

Metadata: TMDB for discovery, movies and artwork; TVDB numbering for series (#728 decision D2); MusicBrainz and
Cover Art Archive for music; Hardcover for books. Lidarr's and Readarr's own metadata services are not used.

Not included: Usenet and a second download client, as in #728.

Licences: all sources are compatible with GPL-3.0 (MIT: Seerr, qbit_manage; Apache-2.0: cross-seed; GPL-2.0 or
later: Jackett, autobrr; GPL-3.0: the rest). cross-seed and qbit_manage need new `NOTICE.md` folders. Bazarr's
vendored provider libraries each need their own licence check before they are copied.

## 4. Frontend

**Base: Sonarr 5.0.0.3190 (20 December 2026, `develop`, commit `f8e9c8e`).** It is a pre-release, so we port from
that commit and review later changes deliberately.

We copy its design, not its build tools: Castrarium stays on Next.js, React and Tailwind, which keeps the existing
pages and URLs. Sonarr's colour tokens become CSS variables that Tailwind reads.

**Shell** (from Sonarr): a 56px full-width header with logo, search and menus; a 220px sidebar that becomes an
overlay on small screens; a page toolbar; content with 32px padding (16px on small screens); poster, overview and
table views; card-style interactive search; light and dark themes and a colour-impaired mode.

**Colour:** [theme-purple.css](theme-purple.css) is Sonarr's theme with only the hues changed: blue-grey surfaces
become purple-grey, and the blue accent becomes purple. Status colours are unchanged, so red still means missing.
[theme-preview.html](theme-preview.html) shows it.

**Which app supplies each page's content**, all inside that one shell:

| Sidebar | Page content from |
|---|---|
| Discover, Requests, Users, Profile | Seerr |
| Series | Sonarr |
| Movies, Collections | Radarr |
| Music | Lidarr |
| Books | Readarr |
| Calendar, Activity, Wanted, System | Sonarr, covering all media types |
| Indexers | Prowlarr |
| Downloaders | Castrarium's own (Gluetun, qBittorrent, Grabber) |
| Settings | Sonarr's layout; each section from the owner in section 3 |

This is the visual rule for the project. Seerr, Radarr, Prowlarr, Lidarr and Readarr still decide
what their pages do; Sonarr decides how they look.

## 5. Order of work

| Stage | Content | Depends on |
|---|---|---|
| 1 | #728 step 0: stop the data-loss paths | nothing |
| 2 | #728 steps 1 to 9, with the worker container split out at step 5 | stage 1 |
| 3 | Sonarr shell and purple theme, then pages one area at a time | can run beside stage 2 |
| 4 | Custom formats, issues, quotas, and the missing autobrr, cross-seed and qbit_manage features | stage 2 |
| 5 | Subtitles | stage 2 |
| 6 | Music | stage 2 |
| 7 | Books | stage 6 |

Stages 5 to 7 are three new applications' worth of work and should not start before movies and series are reliable.

## 6. Decisions (accepted 28 December 2026)

| # | Question | Decision |
|---|---|---|
| T1 | Run background work in a separate worker container? | Yes |
| T2 | Keep Redis, changing #728 D4? | Yes; state stays in Postgres only |
| T3 | Sonarr's look as the visual rule, replacing Seerr's? | Yes |
| T4 | Subtitles as a Python container using Bazarr's providers, not a Go rewrite? | Yes |
| T5 | Leave Usenet out? | Yes |
| T6 | A Castrarium controller as the only Docker client? (#777) | Proposed |
