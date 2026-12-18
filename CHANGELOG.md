# Changelog

All notable changes to Castrarium are documented here. Format loosely follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/) once tagged, per
[`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md).

## [0.1.7] - 2026-12-18

Auto-requesting from your Plex watchlist, a Tautulli-backed "Recently Watched" row, full admin
backup/restore, and a broad pass of Users/Requests/Discover/Blocklist refinements, plus the first
foundational pieces of the Indexers (Prowlarr-equivalent) subsystem.

### Added

- **Auto-Request via Plex Watchlist (#154)**: per-user "sync my watchlist" toggles (Settings ->
  Profile) that auto-request a movie/season the instant it's added to Plex, via a new background
  job running every 3 minutes. A user's own declined auto-request for a title is never
  re-auto-requested.
- **Recently Watched via Tautulli (#170)**: a new "Recently Watched" row on the profile page,
  backed by a new Settings -> Plex -> Tautulli section. Requires both a configured Tautulli
  instance and a configured Plex server connection; otherwise the row simply doesn't appear.
- **Full PostgreSQL backup/restore (#223)**: Settings -> Backup — Backup Now, a list with
  download/restore/delete, and a "Restore from File..." disaster-recovery upload path. A full
  `pg_dump`, not a config-only export.
- **Application-wide first-run setup wizard (#227)**.
- **Changelog + update-available check (#214)**: Settings -> About now shows this changelog and
  whether a newer release exists.
- **Login Methods toggles + global request quota settings (#152, #153)**.
- **Gotify / ntfy.sh notification agents, plus indexer-domain trigger events (#231, #233)**.
- **Per-user quota display with a progress ring (#169)** on the Profile and admin User Detail
  pages.
- **Users list**: search/sort/pagination and bulk-select/bulk-edit (#166, #167), a sortable table
  replacing the old stacked rows (#204), all ~23 already-defined permission bits now surfaced in
  both Users settings and the per-user edit form (#205), and an "Owner" role label with Delete
  hidden for user id 1 (#206).
- **Requests page**: media-type/status filters, sort, and pagination (#217); quality-profile
  display and a Remove from Radarr/Sonarr action (#220).
- **Discover/Browse**: Release Date and Title sort options (#202), a hover Request button on
  poster cards (#183), and real posters on watchlist items via a per-item TMDB lookup (#203).
- **Blocklist**: poster and "blocked by" attribution on entries (#211).
- **Issue detail page**: a backdrop hero + Last Updated fact (#208), and a Play on Plex deep link
  (#209).
- `PermissionRecentView`/`PermissionWatchlistView` permission gates (#151).
- Every version tag now automatically becomes a real GitHub Release (#216); new issues are now
  auto-added to the project board.

### Fixed

- A Discover/Profile crash (#224).
- Blocklist/Search's dev-proxy regex didn't match a real search request (#213).
- A dev/test Postgres collision where every integration-test run was silently truncating the live
  dev backend's own database — test fixtures now use a dedicated `castrarium_test` database.

### In progress (not yet user-facing)

- **Indexers (Prowlarr-equivalent, epic #7)**: a Castrarium-native indexer-definition engine with
  filter chains and ordered, cross-referencing fields, a FlareSolverr/ByParr Cloudflare-challenge
  solver client, the first batch of Jackett-derived indexer-definition translations (#239), and a
  nav/layout route shell (#228) have all landed, but there is no working indexer list or search UI
  yet — tracked under #7 and its remaining open sub-issues.

### Internal

- `AGENTS.md`: added the "Reference fidelity verification" policy (#254); reserved the `autobrr`
  domain and documented the optional-worker-binary exception (#241, #244, #245); required a
  separate git worktree per piece of work (#218); recorded the Jackett indexer-definitions license
  review (#184, #230, #234, #235).
- Fixed pre-existing `oxlint` warnings and bumped deprecated Node-20 GitHub Actions to their
  Node-24-compatible minimums (#249).

## [0.1.6] - 2026-12-17

A systematic, read-only page-by-page audit against a real Seerr instance (#121) found Castrarium's
frontend was functionally thinner than Seerr's in several places. This release closes every gap
the audit found.

### Added

- **Account menu (#120)**: the header's plain-text/"Log out" link replaced with an avatar +
  dropdown menu.
- **Admin per-user detail page (#122)**: `/admin/users/:id`, reusing the existing profile view
  (stat tiles, recent requests, watchlist) scoped to another user, reachable from the Users list.
- **Discover rows (#123)**: Recently Added (live Plex-server lookup), Recent Requests, Your
  Watchlist, Studios, and Networks rows, plus `company`/`network`/`keyword` discover filters.
- **Media detail page (#124)**: a Crew section, a Recommendations carousel, an info sidebar
  (status, original language, budget/revenue, production country, studios/networks), clickable
  keyword/tag pills, external rating badges (Rotten Tomatoes/IMDb, via OMDB by default with a
  fallback to Seerr's own best-effort sources), a "Currently Streaming On" row (TMDB watch
  providers), and a "Play on Plex" deep link for titles found in the configured Plex server's
  library.
- **Settings tabs (#125, #133)**: Users (default permissions for new accounts), Metadata
  Providers, Plex (server status), Network (status), Logs (an in-app log viewer backed by a
  capped Redis list), Jobs & Cache (a real cron-backed job scheduler, shipped with no jobs
  registered yet -- nothing in Castrarium today needs periodic scheduling -- and Redis cache
  key-count/flush controls), and About (version/build info).

### Fixed

- A Vite dev-server proxy bug where a hard navigation/direct link to `/movies/:id`, `/requests`,
  `/issues`, `/discover/watchlist`, or `/search` could be served by the Go backend instead of the
  React app (dev-only; production was unaffected).
- `cmd/castrarium`'s own startup/shutdown log lines were bypassing the new Logs tab's capture.
- The Settings page's tab bar had no wrapping, silently overflowing off-screen once the tab count
  reached 10.

## [0.1.5] - 2026-12-17

### Fixed

- `install.sh` never re-pulled the application image on re-run — `docker compose up -d` alone
  only starts whatever image is already cached locally under the compose file's tag, so a host
  that was already set up kept silently serving its original build even after a new release was
  published and the installer was re-run. Found live during the `v0.1.4` smoke test: a re-run
  still served a build predating the brand-identity work (#87). `install.sh` now runs
  `docker compose pull` before starting the stack, and `deploy/docker/README.md` documents
  `docker compose pull && docker compose up -d` as the supported way to move to a new release.

## [0.1.4] - 2026-12-17

Epic #40 (Frontend: Web UI) is now complete: every planned Seerr-equivalent screen exists and is
wired to the real backend, not just Discover/Search/Login from the first slice.

### Added

- **Media detail pages (#90)**: `/movies/:id` and `/series/:id` — backdrop + poster hero,
  overview, genres, cast, (for TV) the season list, and the Request button that drives the whole
  point of a request portal, reflecting pending/already-requested/available status.
- **Watchlist page (#92)**: `/discover/watchlist` — the signed-in user's synced Plex watchlist,
  reusing the same poster-card treatment as discover/search.
- **Issue reporting & management (#93)**: a "Report an Issue" action on media detail pages, and
  `/issues` + `/issues/:id` for the list/detail/comment/resolve/reopen workflow.
- **Admin: users & blocklist (#94)**: `/admin/users` (list, create a local account, import Plex
  users, edit, delete) and `/admin/blocklist` (search-and-block, unblock).
- **Admin: settings (#95)**: `/admin/settings` — General app settings, Radarr/Sonarr connection
  management (add, test, remove), and notification agent configuration with a new
  send-test-notification action for Discord/Slack/Telegram/webhook.
- **My Profile and password reset (#96)**: `/profile` (account overview, request stats, recent
  requests, watchlist, an inline display-name edit) and the full forgot-password /
  reset-password flow for local accounts, linked from the sign-in page.

### Fixed

- **#100**: `ApproveRequest` no longer leaves a request stuck in `Approved` status with no way
  back if the TMDB lookup or the Radarr/Sonarr send fails partway through — the status now only
  flips once the send actually succeeds, so a failed approval is simply retryable.
- `install.sh` now auto-heals a `.env` `POSTGRES_PASSWORD` that drifted from what the already-
  initialized Postgres volume was created with, instead of leaving the stack unable to start.

### Known limitations

- No person detail pages yet — there is no `GET /person/{id}` backend route.
- Requesting a TV show always requests every season; there is no per-season picker.
- Importing Jellyfin users has no discovery UI — the backend endpoint takes explicit user ids
  with nothing yet to list candidate accounts from the Jellyfin server.
- Admin settings' General tab, and the admin/profile edit forms, cover the fields this backend
  actually persists today, not the full field set a real Seerr instance's own settings/permissions
  UI has (e.g. per-user discover/streaming region and language preferences, a full granular
  permissions editor) — tracked as further scope, not silently dropped.

## [0.1.3] - 2026-12-16

### Added

- **Local admin bootstrap**: the very first account can now be created directly with just an
  email and password, no Plex or Jellyfin required — a Castrarium-specific addition (real Seerr
  has no local-only bootstrap path; verified directly against its source). `GET
  /auth/setup-status` reports whether an admin exists yet; the login page shows a dedicated setup
  screen (Plex, Jellyfin, or local) until one does, then the normal sign-in page for everyone
  after. Accepts the same "first to reach it wins" tradeoff Plex/Jellyfin bootstrap already has.

### Fixed

- Plex sign-in crashed with `crypto.randomUUID is not a function` on any deployment reached over
  plain HTTP via a LAN IP or hostname (not HTTPS or `localhost`) — `crypto.randomUUID()` only
  exists in a browser "secure context". Replaced with `crypto.getRandomValues()` + manual UUID
  formatting, which works everywhere.
- The login page's error banner is shared across the Local/Jellyfin tabs but never cleared on tab
  switch, so a Plex error could appear to be a Jellyfin error too. Now clears on switch.
- Default HTTP port changed from 8080 to 6949 (every reference: backend config, Docker image,
  compose profile, install script, frontend dev proxy, docs).

## [0.1.2] - 2026-12-16

Patch release: `install.sh`'s y/N prompts silently never read input when run as documented
(`curl ... | bash` consumes the script's own stdin), and it left `.env` for you to hand-edit.

### Fixed

- `install.sh` prompts now read from `/dev/tty` directly, and the documented quick-start command
  changed to `sudo bash -c "$(curl -fsSL ...)"` (never touches stdin at all) — both independently
  fix the prompts not receiving input.
- A Windows edit had reintroduced CRLF line endings into `install.sh`, which broke it at runtime
  (`set -euo pipefail\r` read as an invalid option). Added `.gitattributes` pinning `*.sh` to LF.

### Added

- `install.sh` now builds `.env` through guided `whiptail` screens instead of leaving it to be
  hand-edited: `POSTGRES_PASSWORD` is generated automatically, `CASTRARIUM_TMDB_API_KEY` is
  prompted for with a link to create one, and `VPN_SERVICE_PROVIDER` is chosen from a menu of
  every provider Gluetun actually supports (verified against Gluetun's own source, not guessed),
  followed by the matching OpenVPN or WireGuard credential prompt.

## [0.1.1] - 2026-12-15

Patch release: v0.1.0's "Try it" quick-start used Windows PowerShell syntax (`copy`) on what's
really a Linux-first deployment target, with no guidance on installing Docker itself — found
immediately by a user testing v0.1.0.

### Added

- `deploy/docker/install.sh`: checks for Docker + the Compose plugin, offers to install them,
  fetches `docker-compose.yml` + `.env.example` if missing, creates `.env`, and stops before
  anything starts rather than running with placeholder values.
- `deploy/docker/README.md` "Requirements" section (supported systems / prerequisites /
  limitations); Linux via `install.sh` documented as the primary path, Windows PowerShell kept
  as its own separate block instead of being the default.

## [0.1.0] - 2026-12-16

First public release — a request portal you can actually download, run, and use end-to-end
against your own Radarr/Sonarr instances. This is an early, testing-focused release: see
"Known limitations" below before deploying it for anyone other than yourself.

### Added

- **Request portal (Login & Search milestone, #6)**: sign in with Plex, Jellyfin, or a local
  account; search and discover movies/TV via TMDB; view media detail pages; submit requests;
  report an issue with already-available media; sync a Plex/Jellyfin watchlist; see the required
  TMDB attribution notice.
- **External media server integration (#43)**: Castrarium talks to your own, separately-run
  Radarr and Sonarr instances over their APIs to fulfill approved requests — it does not manage
  a media library itself in this release.
- **Admin settings (#49)**: a real settings subsystem replacing the earlier env-var-only config
  for most day-to-day configuration.
- **Outbound notifications (#50)** and **blocklist management (#51)**.
- **Web UI (#40, first slice)**: a Vite/React/TypeScript single-page app, served directly by the
  Castrarium binary — no separate frontend container.
- **Production Docker image (#41, first slice)**: a multi-stage build producing a minimal runtime
  image, a production `docker-compose.yml` profile (Castrarium + Postgres + Redis + Gluetun +
  qBittorrent), a CI pipeline (build/test/image/SBOM), and a published, publicly-pullable image at
  `ghcr.io/fouchger/castrarium`.

### Known limitations

- **No self-serve local registration.** The very first account must be created by signing in with
  Plex or a Jellyfin administrator account — this bootstraps that account as Castrarium's admin,
  the same way Plex-based Seerr/Overseerr setups work. Local email/password accounts can be
  created by an admin afterward, but there is no public sign-up form.
- **Indexers, Downloaders, Movies, TV Series, Music, and Subtitles milestones are all deferred**
  past this release (see `docs/project-board.md`'s "V1 scope" decision) — Castrarium does not yet
  talk to an indexer or a download client directly, and does not yet manage a media library
  on disk itself. This release is a genuine Seerr-equivalent request portal, not yet a
  Radarr/Sonarr/Prowlarr replacement.
- The production image's GHCR publishing pipeline is newly fixed as of this release; treat the
  `:dev` and `:0.1.0`/`:latest` tags as early and report any pull/run issues.

[0.1.5]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.5
[0.1.4]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.4
[0.1.3]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.3
[0.1.2]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.2
[0.1.1]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.1
[0.1.0]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.0
