# Seerr

- **Upstream:** https://github.com/seerr-team/seerr (a community fork of Overseerr by `sct`)
- **License:** MIT (verified 2026-12-25 against the upstream repo's own `LICENSE` file)
- **Copyright:** Copyright (c) 2020 sct
- **Local copy of license text:** [`../LICENSES/MIT-seerr.txt`](../LICENSES/MIT-seerr.txt)

## Compatibility

MIT is permissive and compatible with inclusion in a GPL-3.0 work (Castrarium, see
[`../../LICENSE`](../../LICENSE)). No additional permissions or restrictions were found beyond
the standard MIT text.

## Scope

Castrarium began as a replica of Seerr, and each page Seerr owns still behaves as Seerr does and keeps every
URL Seerr exposes working (see [the target architecture](../../docs/design/target-architecture.md)). In practice
this makes Seerr the primary upstream reference for nearly the whole application — its Go
backend is a translation of Seerr's Node/Express API routes and data model, and its Next.js
frontend translates Seerr's own React component tree, both kept in continuous sync with
upstream rather than ported once in a single batch. Most individual files already name the
specific upstream file or concept they mirror in their own doc comment (the convention
`// X mirrors upstream's Y`), which is this codebase's actual, current record of what came from
where; the table below is a representative sample, not an exhaustive enumeration of every file
that has ever mirrored an upstream shape.

## Upstream reference

- **Audit baseline (2026-12-25):** `develop`, latest release noted on the upstream repo at the
  time of this check.

## Representative ported/translated files

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| — | `internal/tmdb/tmdb.go` | `server/api/themoviedb/index.ts`, `server/models/Search.ts`, `server/models/Person.ts`, `server/models/common.ts` | TMDB client translated to Go; reuses the same public TMDB API key Seerr ships in its own open-source repo. |
| — | `internal/settingsapi/settings.go` | `server/lib/settings/index.ts` | Settings shape (field names, `PlexSettings`/`Library`/`MetadataSettings`/`TautulliSettings`) mirrored 1:1 so the persisted JSON stays structurally compatible. |
| — | `internal/settingsapi/notifications.go` | upstream's `NotificationAgentConfig`/notification agent settings shapes | Per-agent settings structs translated field-for-field. |
| — | `internal/models/media.go`, `internal/models/discover_slider.go` | upstream's `MediaStatus`, `MediaRequestStatus`, `DiscoverSliderType`, `defaultSliders` enums | Enum values and the built-in discover slider defaults translated to Go constants. |
| — | `internal/db/media.go`, `internal/db/blocklist.go`, `internal/db/watchlist.go` | upstream's media/blocklist/watchlist entities and duplicate-request error behavior | Error cases (`DuplicateMediaRequestError`, `BlocklistedMediaError`, already-blocklisted 412) translated to Go sentinel errors with the same semantics. |
| — | `internal/httpapi/user_handlers.go` | upstream's `canModifyUser`/`canMakePermissionsChange` authorization rules, `constants/user.ts` | Owner-only (user id 1) permission rules and masked-secret display translated directly. |
| — | `internal/httpapi/ratings_handlers.go`, `internal/ratings/rottentomatoes.go` | upstream's `RatingResponse`/`RTRating` shapes | Combined ratings response shape translated to Go. |
| — | `internal/plexsync/scan.go` | upstream's Plex scanner `getMediaIds()` | GUID-to-TMDB-ID resolution strategy (tmdb:// direct, imdb://, tvdb:// via find-by-external-id) translated to Go. |
| — | `internal/plexapi/devices.go`, `internal/plexapi/server.go` | upstream's Plex API client (`plexDirectConnections` derivation, connection-test timeout) | Connection-selection and timeout behavior translated to Go. |
| — | `internal/notifications/notifications.go` | upstream's `hasNotificationType` | Test-notification-always-sends behavior translated to Go. |
| — | `internal/applog/applog.go` | upstream's Settings > Logs cascading severity filter | Log level filtering semantics translated to Go. |
| — | `web/src/components/Discover/constants.ts` | upstream's zod-validated `QueryFilterOptions` | Discover filter option shape translated to TypeScript (Zod schema swapped for this codebase's own validation approach). |
| — | `web/src/components/RequestModal/index.tsx` | upstream's `MANAGE_REQUESTS`/`AUTO_APPROVE` permission check | Auto-approval banner condition translated directly. |
| — | Most of `web/src/components/Settings/*`, `web/src/components/Layout/Sidebar`, and `web/src/pages/settings/*` | upstream's own Settings pages and sidebar navigation | Ongoing, page-by-page translation per the 100%-parity rule; each new Settings subpage is built by reading the matching upstream page and porting its layout, copy and behavior. |
| 2026-12-29 | `internal/notifications/notifications.go`, `internal/httpapi/request_notifications.go` | `server/lib/notifications/index.ts`, `server/lib/notifications/agents/*.ts`, `server/entity/MediaRequest.ts` (3592e19) | Who hears about a request: approvers or the requester. |
| 2026-12-29 | `internal/notifications/notifications.go`, `internal/db/user_notifications.go`, `web/src/components/Settings/Notifications/NotificationsEmail.tsx` | `server/lib/notifications/index.ts`, `server/entity/UserSettings.ts`, `src/components/Settings/Notifications/NotificationsEmail.tsx` (3592e19) | Which types an agent and a user get, and the default for choices never saved. |

Dates are left blank above because most of this translation work predates this ledger's own
creation (2026-12-25) and wasn't tracked file-by-file as it happened; new entries added after
this date should include the date they were ported.
