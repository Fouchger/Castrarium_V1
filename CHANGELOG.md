# Changelog

All notable changes to Castrarium are documented here. Format loosely follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/) once tagged, per
[`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md).

## [Unreleased]

Everything below is merged to `dev` but not yet cut as a release; collected here now so the next
release's changelog entry doesn't have to reconstruct it from commit history.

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

[0.1.2]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.2
[0.1.1]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.1
[0.1.0]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.0
