# Changelog

All notable changes to Castrarium are documented here. Format loosely follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/) once tagged, per
[`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md).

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

[0.1.0]: https://github.com/Fouchger/Castrarium/releases/tag/v0.1.0
