# Overseerr / Jellyseerr / Seerr

- **Upstream:**
  - https://github.com/sct/overseerr (original project; the upstream README now states it is
    archived/superseded by Seerr — kept here as the historical origin of the ported logic)
  - https://github.com/Fallenbagel/jellyseerr (Jellyfin-focused fork of Overseerr)
  - https://github.com/seerr-team/seerr (the current, unified successor merging Overseerr and
    Jellyseerr)
- **License:** MIT License — full text at [`../MIT.txt`](../MIT.txt)
- **Copyright:** Overseerr/Jellyseerr/Seerr contributors (see each upstream repository's own
  `LICENSE` file for the authoritative copyright holders — originally attributed to the Overseerr
  author "sct")

## How Castrarium uses this project

Castrarium's media-request domain (`internal/requests/`) reimplements Overseerr/Jellyseerr/Seerr's
functionality (a user-facing request portal for movies/series/music that queues approved requests
into the movies/series/music domains) in Go. Where specific request-workflow logic, approval
rules, or notification flows are translated or adapted from this TypeScript codebase rather than
designed independently, the Go file carries a header identifying the exact upstream project, file,
and commit it was ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

MIT is a permissive, GPL-3.0-compatible license: Castrarium may combine ported MIT-licensed logic
into its overall GPL-3.0-licensed codebase, provided the original MIT copyright notice and
permission notice are preserved. This NOTICE file, together with the required header on each
ported file, satisfies that requirement.

## Files containing ported/adapted Overseerr/Jellyseerr/Seerr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| [`internal/db/user.go`](../../internal/db/user.go) | `server/entity/User.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/entity/User.ts) | MIT, Copyright (c) 2020 sct | Adapted data model (fields, the `filteredFields`-equivalent JSON-exclusion mechanism) | TypeORM entity → Go struct + pgx repository; dropped locale/avatar/quota fields (out of scope for Login & Search); case-folds email at the repository layer | — (pending administrator review) |
| [`internal/cache/session.go`](../../internal/cache/session.go) | `server/entity/Session.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/entity/Session.ts) | MIT, Copyright (c) 2020 sct | Adapted concept (session id + user id + expiry) | Redis-backed instead of Postgres/TypeORM-backed; storage engine changed, not the session shape | — (pending administrator review) |
| [`internal/db/migrations/0001_create_users.sql`](../../internal/db/migrations/0001_create_users.sql) | `server/entity/User.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/entity/User.ts) | MIT, Copyright (c) 2020 sct | Adapted schema | TypeORM column definitions → a plain SQL migration, same reasoning as `user.go` | — (pending administrator review) |
| [`internal/auth/auth.go`](../../internal/auth/auth.go) | `server/routes/auth.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Ported the local-auth login path only (bcrypt verify, cost 12, session issuance); Plex/Jellyfin SSO paths in the same upstream file are tracked separately, not yet ported | Express route handler → a Go service with a Login/Logout/Authenticate API; generic `ErrInvalidCredentials` for every failure case, matching upstream's intent of not revealing which case occurred | — (pending administrator review) |
| [`internal/api/auth.go`](../../internal/api/auth.go) | `server/routes/auth.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Adapted HTTP surface (`POST /auth/local`, `GET /auth/me`, `POST /auth/logout`) | Express middleware/route pattern → Go `net/http` handlers; cookie-only session (no JWT), matching upstream | — (pending administrator review) |
| [`internal/auth/permissions.go`](../../internal/auth/permissions.go) | `server/lib/permissions.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/lib/permissions.ts) | MIT, Copyright (c) 2020 sct | Adapted concept (a bitmask int, an ADMIN flag that short-circuits every check, and/or combination semantics) | Reimplemented idiomatically in Go rather than transliterated; flag bit values assigned independently of upstream's own bit ordering, since nothing depends on matching it | — (pending administrator review) |
| [`internal/auth/plex.go`](../../internal/auth/plex.go) | `server/api/plextv.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/api/plextv.ts) | MIT, Copyright (c) 2020 sct | Ported two calls only (`GetUser`/`GET /users/account.json` JSON, `CheckUserAccess`/`GET /api/users` XML); watchlist-related methods in the same upstream file use a different base URL and are out of scope | axios client → `net/http` + `encoding/json`/`encoding/xml`; `CheckUserAccess` preserves upstream's fail-closed behavior (any error → false, never surfaced) | — (pending administrator review) |
| [`internal/auth/plex_login.go`](../../internal/auth/plex_login.go) | `server/routes/auth.ts` (the `POST /auth/plex` handler) @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Ported the bootstrap/access-check/auto-create decision logic | User id=1 as "the admin" record kept as-is (matches upstream's own convention, no new "is main user" column added); `newPlexLogin` toggle reimplemented as `PlexLoginConfig.AutoCreateAccounts`, env-var-backed for now (see `internal/config`) pending a real settings feature | — (pending administrator review) |
| [`internal/auth/jellyfin.go`](../../internal/auth/jellyfin.go) | `server/api/jellyfin.ts` @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/api/jellyfin.ts) | MIT, Copyright (c) 2020 sct | Ported `login` (incl. the X-Forwarded-For retry fallback), the three Quick Connect calls, and `createApiToken`'s two-step create-then-list pattern | Identifies as **"Castrarium"**, never "Seerr", in the Authorization header's Client/Device fields and the device-id scheme (`BOT_castrarium`, not `BOT_seerr`) -- verified by a dedicated test; the four-way login error classification (InvalidCredentials/InvalidUrl/ConnectionError) is simplified to two cases, since nothing branches on the finer distinction yet | — (pending administrator review) |
| [`internal/auth/jellyfin_login.go`](../../internal/auth/jellyfin_login.go) | `server/routes/auth.ts` (the `POST /auth/jellyfin` and Quick Connect handlers) @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Ported the bootstrap (incl. minting a permanent admin API token)/match-by-id/auto-create logic, the optional local-fallback-password-at-creation behavior, and Quick Connect's bootstrap-blocking + Jellyfin-only gating | Server connection details (hostname/port/useSsl/urlBase) come from Castrarium's own config (`JellyfinServerConfig`) rather than the login request body, the same deliberate stopgap as Plex's `MachineID` -- a safer default (no request can point a login attempt at an arbitrary host), not a dropped feature | — (pending administrator review) |
| [`internal/auth/password_reset.go`](../../internal/auth/password_reset.go) | `server/routes/auth.ts` (reset-password handlers) + `server/entity/User.ts` (`resetPassword`/`setPassword`) @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Ported the request-always-succeeds (never reveal account existence), 24h token expiry, and minimum-password-length behavior | **Deliberate fix, not a port**: clears the reset token itself on successful use, not just its expiration date -- upstream only nulls the expiration, leaving the token value still matchable if the expiry check were ever bypassed; verified by a test that reuses a spent token and expects rejection. Email sent via `internal/notifications`' plain-text `EmailSender`, not upstream's `PreparedEmail` template system (which doesn't exist here) | — (pending administrator review) |
| [`internal/api/password_reset.go`](../../internal/api/password_reset.go) | `server/routes/auth.ts` (the `POST /auth/reset-password` and `POST /auth/reset-password/:guid` handlers) @ [`a60e1da`](https://github.com/seerr-team/seerr/blob/a60e1da63d94d28c417141ce49eeb25faaaf4b5a/server/routes/auth.ts) | MIT, Copyright (c) 2020 sct | Adapted HTTP surface | Express route params → Go's `r.PathValue`; 400 (not upstream's 500) for an invalid/expired token or a too-short password, more conventional REST status usage for a client error | — (pending administrator review) |

Prior entry removed: this table previously read "none yet." The above is the first ported code
under this project; see issue [#16](https://github.com/Fouchger/Castrarium/issues/16).
