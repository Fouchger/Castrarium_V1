# Developer 3: platform, security, Seerr features and frontend

You make the product safe to work on, secure and installable, complete the Seerr side, and give it the Sonarr look in purple.

Read first: [team rules and coverage](README.md), [target architecture](../design/target-architecture.md), [purple theme](../design/theme-purple.css) and [preview](../design/theme-preview.html).

**You own:** compose files, Dockerfiles, `.github/`, `install.sh`, `internal/{auth,db,dockerctl,dotenv,config,settingsapi,plexapi,jellyfinapi,embyapi,tmdb,ratings,cache,ratelimit,applog,redact,version,githubrepo,nextjs}`, request and user features, the `web/` shell, theme and shared components.
**You do not own:** grab, tracking, import and notifications delivery (Developer 1); parsing, matching and indexers (Developer 2).

## Every issue is done when

- its acceptance criteria are met and a test proves it;
- behaviour matches the source application that owns it, and source URLs work;
- ported files name their upstream file and commit, with a `NOTICE.md` row;
- the wiki and `docs/` describe what changed;
- CI passes, Fouchger approves, the board is up to date.

## Your work, in order

Work top to bottom. Within a phase take P0, then P1, P2, P3. If an issue is blocked, say why on it and take the next.

### Phase A: CI and database safety

Start now, in the order listed. Developer 1's new tables are waiting on #718 and #724.

| Issue | Priority | Task |
|---|---|---|
| #560 | P1 | Images are published and released without waiting for tests |
| #561 | P1 | CI skips database tests and the codebase has very thin test coverage |
| #718 | P1 | No database backup or restore |
| #724 | P2 | Migrations have no ordering, checksum or downgrade protection |
| #717 | P1 | PostgreSQL major upgrades have no path and crash-loop existing installs |

### Phase B: urgent platform, security and Seerr work

Every remaining P0 and P1. #736 is blocked until Developer 1 delivers the worker process (#735): take the next one meanwhile.

| Issue | Priority | Task |
|---|---|---|
| #557 | P1 | Socket proxy still grants host root; compose comments claim the opposite |
| #558 | P1 | Containers run as root with no PUID/PGID, so qBittorrent cannot write to /data |
| #559 | P1 | Next.js child is not supervised and the app container has no healthcheck |
| #562 | P1 | Production images build on end-of-life Go, Node and Alpine versions |
| #736 | P1 | castrarium-worker container in compose, images and installer |
| #666 | P1 | An unset CASTRARIUM_HOST_DIR makes the app create downloaders on stray host folders |
| #670 | P1 | VPN passwords containing $ are silently corrupted by Compose interpolation |
| #577 | P1 | Sign-in limiter lets an unauthenticated client exhaust server memory |
| #578 | P1 | Jellyfin and Emby accounts are auto-created even when new sign-ins are disabled |
| #703 | P1 | Source-application URLs 404: no redirect layer for Seerr, *arr or Prowlarr routes |
| #687 | P1 | Request button is hidden for partially available, processing and deleted titles |
| #689 | P1 | Seerr's Issues feature is absent |
| #690 | P1 | Jellyfin and Emby libraries are never synced on a schedule |
| #704 | P1 | Request management missing from detail pages and collections |

### Phase C: platform and containers

Done, with phase B, when a clean install and an upgrade both work on amd64 and arm64, without root.

| Issue | Priority | Task |
|---|---|---|
| #563 | P2 | Server has no graceful shutdown; updates and mount changes kill work in flight |
| #564 | P2 | App self-recreate is fire-and-forget and concurrent compose actions are unguarded |
| #565 | P2 | In-app update leaves solver, Redis, proxy and compose file on old versions |
| #566 | P2 | Floating image and tool versions make builds and upgrades unreproducible |
| #567 | P2 | No versioned image tags; update check and installer ignore the chosen channel |
| #568 | P2 | Images are amd64 only, so installation fails on ARM hosts |
| #569 | P2 | Flat network with fixed DB password lets any sidecar reach Postgres and Redis |
| #573 | P2 | Workflows use an admin personal token that bypasses branch protection |
| #676 | P2 | Separate library and download mounts defeat hardlinks and can hide paths from qBittorrent |
| #677 | P2 | Every VPN, WebUI and Docker Hub secret is exposed to containers that do not need it |
| #678 | P2 | Changing the WebUI or torrenting port breaks access to qBittorrent |
| #679 | P2 | No VPN port forwarding support |
| #680 | P2 | The UI can disable the VPN kill switch, and gluetun restarts strand qBittorrent |
| #575 | P3 | Docs and wiki omit the grabber service; dev stack differs from production |

### Phase D: security

Done, with phase B, when the permission guard of every route is tested.

| Issue | Priority | Task |
|---|---|---|
| #579 | P2 | New users have no permissions by default and cannot request anything |
| #580 | P2 | Permission editor offers permissions that nothing enforces |
| #581 | P2 | User management is missing quotas, import, linking and bulk edit |
| #582 | P2 | Admin APIs return stored passwords, keys and tokens in clear text |
| #583 | P2 | No CSRF protection beyond SameSite=Lax cookies |
| #584 | P2 | Rate limits collapse to one bucket behind a reverse proxy |
| #585 | P2 | Failed sign-ins and account changes are not logged |
| #586 | P2 | An unclaimed install gives admin to the first visitor who reaches it |
| #589 | P2 | No automated test of the permission guard on each route |
| #590 | P3 | Any signed-in user can read the library and server file paths |
| #591 | P3 | No security headers on any page |
| #592 | P3 | API key handling is fail-open for bad X-API-User and not constant time |

### Phase E: purple theme, Sonarr shell and frontend quality

Restyle a page only when its owner has no open pull request on it. Every existing and source URL must work.

| Issue | Priority | Task |
|---|---|---|
| #737 | P2 | Purple theme from Sonarr 5 colour tokens |
| #738 | P2 | Sonarr 5 application shell |
| #739 | P2 | Restyle existing pages into the Sonarr 5 design |
| #707 | P2 | About 72% of UI strings are untranslated in the 37 offered languages |
| #708 | P2 | TMDB content ignores the user's language and discover region preferences |
| #709 | P2 | Failed loads and failed actions leave endless spinners or silent no-ops |
| #711 | P2 | Frontend has no tests or lint step |
| #740 | P2 | System pages and Statistics, from Sonarr |
| #722 | P2 | Sessions and history tables grow without limit |
| #712 | P3 | PWA assets ship but manifest and service worker are never linked |
| #713 | P3 | Request modal lacks dialog semantics and keyboard handling |
| #747 | P3 | Gluetun server selection and provider options |

### Phase F: Seerr features

Developer 1 owns request status, notification delivery and the media server scanners; you own the request features, screens and media server clients. 4K is out of scope: remove its permissions and controls (#695, #580).

| Issue | Priority | Task |
|---|---|---|
| #693 | P2 | Request and discover settings are saved but have no effect |
| #694 | P2 | Request quotas are not implemented |
| #695 | P2 | 4K requests, request editing and override rules are missing |
| #696 | P2 | Plex watchlist auto-request is not implemented |
| #699 | P2 | Tag blocklist runs only on settings save and clears entries while rebuilding |
| #700 | P2 | Search drops people from results |
| #701 | P2 | Request lifecycle, scanners and notification routing are largely untested |
| #705 | P2 | Request button stays after a successful request from a detail page |
| #741 | P2 | Missing Seerr pages and media management |

### Phase G: documentation



| Issue | Priority | Task |
|---|---|---|
| #639 | P3 | Series wiki page describes a UI and behaviour that no longer exist |

## Review modules you close

Close each when all its sub-issues are closed and its comparison table has no open gap.

| Issue | Priority | Module |
|---|---|---|
| #556 | P1 | Review: Platform, containers and repository structure |
| #576 | P1 | Review: Security, authentication, users and settings |
| #682 | P1 | Review: Discover, requests, media servers and notifications (Seerr parity) |
| #702 | P1 | Review: Web frontend, look and feel and URL parity |
| #714 | P1 | Review: Database and data model |

## Start your session with

> I am Developer 3. Read CLAUDE.md, docs/team/README.md, docs/team/developer-3-platform-ui.md and docs/design/target-architecture.md.
> Then take my next unblocked issue: assign it to me, work in a new worktree and branch, write the tests first,
> and open a pull request into dev.
