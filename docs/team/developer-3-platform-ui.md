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

## Done

| Issue | Task | Pull request |
|---|---|---|
| #560 | Publishing waits for tests | #757 |
| #561 | Database tests and API suite in CI | #776 |
| #724 | Migration protection | #779 |
| #717 | PostgreSQL major upgrades | #788 |
| #789 | Faster pull request CI | #790 |

## Your work, in order

Status on 29 December 2026. Each batch below is **one branch and one pull request** ([rule 1](README.md#rules-for-everyone)).
Take the batches top to bottom. If a batch is blocked, take the next one which is not.

### 3.1. Finish backups

Can start now.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #718 | P1 | No database backup or restore | Partial (#783). Backup page and backup upload; the wiki pages for backups and the PostgreSQL upgrade are also owed |

### 3.2. Sign-in security

| Issue | Priority | Task | Status |
|---|---|---|---|
| #577 | P1 | Sign-in limiter lets an unauthenticated client exhaust server memory | Open |
| #578 | P1 | Jellyfin and Emby accounts are auto-created even when new sign-ins are disabled | Open |
| #586 | P2 | An unclaimed install gives admin to the first visitor who reaches it | Open |
| #583 | P2 | No CSRF protection beyond SameSite=Lax cookies | Open |
| #584 | P2 | Rate limits collapse to one bucket behind a reverse proxy | Open |

### 3.3. Container basics

| Issue | Priority | Task | Status |
|---|---|---|---|
| #558 | P1 | Containers run as root with no PUID/PGID, so qBittorrent cannot write to /data | Open |
| #559 | P1 | Next.js child is not supervised and the app container has no healthcheck | Open |
| #562 | P1 | Production images build on end-of-life Go, Node and Alpine versions | Open |
| #563 | P2 | Server has no graceful shutdown; updates and mount changes kill work in flight | Open |

### 3.4. Compose correctness

| Issue | Priority | Task | Status |
|---|---|---|---|
| #666 | P1 | An unset CASTRARIUM_HOST_DIR makes the app create downloaders on stray host folders | Open |
| #670 | P1 | VPN passwords containing $ are silently corrupted by Compose interpolation | Open |
| #676 | P2 | Separate library and download mounts defeat hardlinks and can hide paths from qBittorrent | Open |
| #678 | P2 | Changing the WebUI or torrenting port breaks access to qBittorrent | Open |
| #771 | P3 | Remove the unused Redis settings from the grabber service | Open |

### 3.5. Docker access, secrets and VPN safety

The design (#803) proposes a controller container for #557. Do not build it until Fouchger says so. The other three can go ahead.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #557 | P1 | Socket proxy still grants host root; compose comments claim the opposite | Blocked: waits for the go-ahead to build the new design (#803, merged) |
| #677 | P2 | Every VPN, WebUI and Docker Hub secret is exposed to containers that do not need it | Open |
| #680 | P2 | The UI can disable the VPN kill switch, and gluetun restarts strand qBittorrent | Open |
| #569 | P2 | Flat network with fixed DB password lets any sidecar reach Postgres and Redis | Open |

### 3.6. Theme and shell

Developers 1 and 2 need these for their screens.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #737 | P2 | Purple theme from Sonarr 5 colour tokens | Open |
| #738 | P2 | Sonarr 5 application shell | Open |

### 3.7. Source URLs and request screens

| Issue | Priority | Task | Status |
|---|---|---|---|
| #703 | P1 | Source-application URLs 404: no redirect layer for Seerr, *arr or Prowlarr routes | Open |
| #687 | P1 | Request button is hidden for partially available, processing and deleted titles | Open |
| #704 | P1 | Request management missing from detail pages and collections | Open |
| #705 | P2 | Request button stays after a successful request from a detail page | Open |
| #713 | P3 | Request modal lacks dialog semantics and keyboard handling | Open |

### 3.8. Seerr Issues

| Issue | Priority | Task | Status |
|---|---|---|---|
| #689 | P1 | Seerr's Issues feature is absent | Open |

### 3.9. Media server sync and search

| Issue | Priority | Task | Status |
|---|---|---|---|
| #690 | P1 | Jellyfin and Emby libraries are never synced on a schedule | Open. You do the API clients; Developer 1 does the scheduled jobs. Use `Part of #690` |
| #700 | P2 | Search drops people from results | Open |
| #699 | P2 | Tag blocklist runs only on settings save and clears entries while rebuilding | Open |

### 3.10. Accounts and permissions

4K is out of scope: remove its permissions and controls.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #579 | P2 | New users have no permissions by default and cannot request anything | Open |
| #580 | P2 | Permission editor offers permissions that nothing enforces | Open |
| #581 | P2 | User management is missing quotas, import, linking and bulk edit | Open |
| #695 | P2 | 4K requests, request editing and override rules are missing | Open |

### 3.11. Secrets, logs and headers

| Issue | Priority | Task | Status |
|---|---|---|---|
| #582 | P2 | Admin APIs return stored passwords, keys and tokens in clear text | Open |
| #585 | P2 | Failed sign-ins and account changes are not logged | Open |
| #590 | P3 | Any signed-in user can read the library and server file paths | Open |
| #591 | P3 | No security headers on any page | Open |
| #592 | P3 | API key handling is fail-open for bad X-API-User and not constant time | Open |
| #589 | P2 | No automated test of the permission guard on each route | Partial (#776: unlisted public routes and open admin areas fail CI). Left: check the permission each route needs |

### 3.12. Updates and releases

| Issue | Priority | Task | Status |
|---|---|---|---|
| #564 | P2 | App self-recreate is fire-and-forget and concurrent compose actions are unguarded | Open |
| #565 | P2 | In-app update leaves solver, Redis, proxy and compose file on old versions | Open |
| #566 | P2 | Floating image and tool versions make builds and upgrades unreproducible | Open |
| #567 | P2 | No versioned image tags; update check and installer ignore the chosen channel | Open |
| #568 | P2 | Images are amd64 only, so installation fails on ARM hosts | Open |
| #573 | P2 | Workflows use an admin personal token that bypasses branch protection | Open |

### 3.13. Restyle and frontend quality

Restyle a page only when its owner has no open pull request on it.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #739 | P2 | Restyle existing pages into the Sonarr 5 design | Open |
| #709 | P2 | Failed loads and failed actions leave endless spinners or silent no-ops | Open |
| #711 | P2 | Frontend has no tests or lint step | Open |
| #712 | P3 | PWA assets ship but manifest and service worker are never linked | Open |

### 3.14. Language and region

| Issue | Priority | Task | Status |
|---|---|---|---|
| #707 | P2 | About 72% of UI strings are untranslated in the 37 offered languages | Open |
| #708 | P2 | TMDB content ignores the user's language and discover region preferences | Open |

### 3.15. Request features

| Issue | Priority | Task | Status |
|---|---|---|---|
| #693 | P2 | Request and discover settings are saved but have no effect | Open |
| #694 | P2 | Request quotas are not implemented | Open |
| #696 | P2 | Plex watchlist auto-request is not implemented | Open |
| #741 | P2 | Missing Seerr pages and media management | Open |

### 3.16. Worker container

| Issue | Priority | Task | Status |
|---|---|---|---|
| #736 | P1 | castrarium-worker container in compose, images and installer | Blocked: needs #735 (Developer 1) |

### 3.17. System pages

| Issue | Priority | Task | Status |
|---|---|---|---|
| #740 | P2 | System pages and Statistics, from Sonarr | Blocked: needs #571 (Developer 1) and #738 |
| #722 | P2 | Sessions and history tables grow without limit | Open |

### 3.18. Tests

Developers 1 and 2 add tests for their own packages in their batches.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #787 | P2 | Test the packages that still have little or no coverage | Open. Your packages only: use `Part of #787` |
| #701 | P2 | Request lifecycle, scanners and notification routing are largely untested | Open. Your packages only: use `Part of #701` |

### 3.19. VPN options

| Issue | Priority | Task | Status |
|---|---|---|---|
| #679 | P2 | No VPN port forwarding support | Open |
| #747 | P3 | Gluetun server selection and provider options | Open |

### 3.20. Documentation

| Issue | Priority | Task | Status |
|---|---|---|---|
| #575 | P3 | Docs and wiki omit the grabber service; dev stack differs from production | Open |
| #639 | P3 | Series wiki page describes a UI and behaviour that no longer exist | Open |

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
> Then take my next unblocked batch: assign its issues to me, work in one new worktree and branch, one commit per
> issue with tests first, and open one pull request into dev which closes them all.
