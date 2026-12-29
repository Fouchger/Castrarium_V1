# Design: discover, requests, users and media servers

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#682](https://github.com/Fouchger/Castrarium/issues/682), [#576](https://github.com/Fouchger/Castrarium/issues/576)

## 1. Purpose and source

Everything a household member does: find a title, ask for it, follow it, report a problem, sign in and manage their
account. Behaviour is Seerr's (`seerr-team/seerr` at `262787e421`); the look is [frontend.md](frontend.md). Requests
for artists, albums, authors and books are added on the same rules.

Related: request status and events are in [download-pipeline](download-pipeline.md) section 6; notification delivery
is in [notifications.md](notifications.md); jobs, logs, cache, network settings and OIDC mechanics are in
[platform.md](platform.md); URLs and API bases are in [api-and-urls.md](api-and-urls.md).

**One difference shapes this document.** Seerr hands a request to separate Radarr and Sonarr servers and then watches
them. Castrarium has one library, so "send to Radarr/Sonarr" becomes "add to our library, monitor, search"
(`request.approved` in the pipeline design), and everything Seerr reads back from those servers it reads from our own
tables. Tools that expect Seerr's server list see one virtual server (section 3.12).

## 2. Features

`Have` = works today. `Partial` = differs from Seerr. `Build` = not there. Paths are in this repository. The only
Seerr feature left out is 4K (no duplicate 4K libraries).

### 2.1 Discover and search

| Feature | State | Gap |
|---|---|---|
| Home sliders: recently added, recent requests, watchlist, trending, popular, upcoming, genres, studios, networks | Partial | `web/src/components/Discover`; watchlist slider depends on #696 |
| Edit home sliders: reorder, enable, reset, add custom (keyword, genre, search, studio, network, streaming service) | Partial | All slider types in `server/constants/discover.ts` |
| Movies and Series browse pages with sort and filter panel | Have | |
| Filters: release dates, studio, genres, keywords, excluded keywords, original language, content rating, runtime, TMDB score, vote count, streaming services, series status | Partial | Each reaches TMDB and survives in the URL |
| Trending page | Have | |
| Upcoming movies / series pages | Build | #741 |
| Genre, keyword and original-language result pages | Build | #741 |
| Studio and network pages | Have | |
| Display language, discover region, original language, streaming region applied to TMDB | Build | Saved but unused (#693, #708) |
| Hide available / requested / blocklisted | Partial | Home sliders only; blocklisted nowhere (#693) |
| Search movies, series, people | Partial | People are dropped (#700) |
| Search prefixes `tmdb:`, `imdb:`, `tvdb:`, `year:` | Build | #700 |
| Keyword and company lookup | Have | |
| "From your lists" row with bulk add and exclude (Radarr Discover) | Build | List rules in [movies.md](movies.md) |
| Music search and row; book search and row | Build | [music.md](music.md), [books.md](books.md) |

### 2.2 Title pages

| Feature | State | Gap |
|---|---|---|
| Movie and series detail: facts, cast, crew, recommendations, similar | Have | Sub-pages exist |
| Ratings (TMDB, IMDb, Rotten Tomatoes), streaming providers, trailer (with YouTube URL setting) | Partial | Apply `youtubeUrl` |
| Release dates by region | Partial | Follow discover region (#693) |
| Series seasons with episodes, air-date badges, anime type | Have | |
| Person page with appearances and crew | Have | |
| Collection page with "request collection" | Partial | #704 |
| "Play on Plex/Jellyfin/Emby" link, iOS Plex link | Build | Needs server item ids (section 4) |
| Status badge, download progress | Partial | From our queue; updates live (#687) |
| Manage slide-over | Build | #741, section 3.8 |

### 2.3 Requests

| Feature | State | Gap |
|---|---|---|
| Request a movie; request all or some seasons | Partial | #683, #684, #720 |
| Partial series requests and special episodes settings | Build | #693 |
| Approve, decline, delete | Have | |
| Retry a failed request | Build | With #683 |
| Get and edit a request | Build | #695 |
| Advanced options: quality profile, root folder, tags, request as another user, bypass quota | Build | #695 |
| Override rules (user, genre, language, keyword → profile, folder, tags) | Build | #695 |
| Request list: filter, media type, sort, per user, paging, counts | Partial | No `GET /request/{id}`; counts only give `pending` |
| Request controls on detail pages and collections | Build | #704, #705 |
| Accessible request dialog | Build | #713 |
| Quotas (global and per user) | Build | #694 |
| Artist, album, author and book requests, with approval and quotas | Build | Section 3.13 |
| Per-server settings (profile, folder, tags, availability, anime, search on add, tag requests) | Build | One set of request defaults, section 3.3 |
| "Open in Radarr/Sonarr" | Build | "Open in library" |
| Radarr/Sonarr sync and download status | Build | Our library and queue are read directly |
| 4K requests, badges and permissions | Not doing | No 4K duplicate libraries. Remove the controls (#580, #695) |

### 2.4 Issues, watchlist, blocklist

| Feature | State | Gap |
|---|---|---|
| Issues: report, list, comment, resolve, reopen, delete, badge count | Build | #689 |
| Local watchlist add/remove | Partial | No watchlist pages (#696) |
| Plex watchlist display and auto-request | Build | #696 |
| Blocklist: add, remove, list, search, collection add/remove | Have | `internal/httpapi/blocklist_handlers.go`, `/blocklist` |
| Blocklist by TMDB keyword, region and language, with per-tag limit | Partial | Runs only on settings save (#699) |

### 2.5 Users and sign-in

| Feature | State | Gap |
|---|---|---|
| Local, Plex, Jellyfin, Emby sign-in; sign-out | Have | #577, #578 |
| OIDC sign-in (from Sonarr) | Build | [platform.md](platform.md) |
| Jellyfin Quick Connect | Build | #581 |
| First-run setup wizard | Partial | #586 |
| Password reset by email, link valid 24 hours | Partial | Lasts 1 hour today (`internal/httpapi/auth_handlers.go`) |
| User list: search, sort, create | Partial | Bulk permission edit (#581) |
| Create local user with a generated password by email | Build | #581 |
| Import users from Plex / Jellyfin / Emby | Build | #581 |
| Import a whole Seerr installation | Build | Section 3.14 |
| Profile pages: overview, requests, watchlist, settings | Partial | No watchlist page (#696); quota tiles are placeholders (#694) |
| Settings: general, password, linked accounts, notifications, permissions | Partial | Linked accounts only knows Plex (#581) |
| Permissions, including "Manage library" | Partial | #579, #580, #589 |
| Avatars: Gravatar, Plex, Jellyfin/Emby via proxy | Partial | Jellyfin avatar proxy and refresh |
| "Email required" warning | Build | With `userEmailRequired` |
| Watch history from Tautulli (title and user) | Build | #741. Settings are saved, nothing reads them |

### 2.6 Media servers and server settings

| Feature | State | Gap |
|---|---|---|
| Plex server discovery, libraries, manual full scan | Partial | |
| Jellyfin / Emby libraries and manual scan | Partial | Never scheduled (#690) |
| Recently-added scans | Build | #690 |
| Availability sync (notice removals) | Build | #685 |
| Season and episode availability from the media server | Build | #686 |
| General settings: title, URL, API key, regions, hide options, locale, version check, image cache | Partial | #693 |
| Network: CSRF protection, forced IPv4, trusted proxy, HTTP proxy, DNS cache, request timeout | Build | #741, #583, #584; [platform.md](platform.md) |
| Jobs: list, run, cancel, edit schedule; cache flush incl. DNS | Partial | #571, #740 |
| Logs, About, releases | Have | |
| Metadata provider for series and anime (TMDB or TVDB) | Build | Section 3.11 |
| Installable web app (PWA), pull to refresh | Partial | #712 |
| Translated interface | Partial | #707 |

## 3. Behaviour

### 3.1 States

| Request status | Value | Meaning |
|---|---|---|
| pending | 1 | Waiting for approval |
| approved | 2 | Being fulfilled |
| declined | 3 | Refused |
| failed | 4 | Fulfilment failed; can be retried |
| completed | 5 | Delivered |

| Media status | Value |
|---|---|
| unknown, pending, processing, partially available, available, blocklisted, deleted | 1 to 7 |

Values are Seerr's and are stored as numbers. A series has the same status per season, and each requested season has
its own request status. Media status is written only by the status calculation in the pipeline design, which applies:

- A title **not** in our library but present on the media server is available (seasons, episodes, albums and book
  formats likewise). For a title in our library, our files decide.
- A manual "mark available, processing, pending or unknown" is stored as `status_override` and holds until the next
  file change for that title. A media server scan never changes library truth.

### 3.2 Creating a request (`POST /api/v1/request`)

Checks in this order, inside one transaction holding a lock on the requesting user and on the title (#720):

| # | Rule | Failure |
|---|---|---|
| 1 | `userId` other than self needs Manage Users or Manage Requests | 403 |
| 2 | Request user has the permission for this kind (section 3.6) | 403 |
| 3 | Quota not exhausted, unless `ignoreQuota` by someone with Manage Requests | 403 |
| 4 | Title not blocklisted | 403 |
| 5 | Movie: no request that is neither declined nor completed; movie not already available (#698) | 409 |
| 6 | Auto-request: none already from this user for this title, unless the media is deleted | 409 |
| 7 | Series: remove seasons already in open requests, or already on the media with a status other than unknown or deleted; remove specials unless enabled; `seasons: "all"` means every season with episodes, never specials | 202 if none left |
| 8 | Series: remaining season count fits the quota | 403 |

Then: the media row is created or moved from unknown/deleted to pending; defaults and override rules are applied; the
request is saved. It is **approved** at once when the caller has Auto-Approve for this kind or Manage Requests,
otherwise **pending**. Approval emits `request.approved`. With partial requests off, a series request must cover every
requestable season.

`serverId` and `languageProfileId` are accepted and ignored. `profileId`, `rootFolder` and `tags` apply directly.
`is4k: true` is refused with 400; `status4k` is always 1.

### 3.3 Request defaults and override rules

Seerr keeps these on each Radarr/Sonarr server entry. Here there is one set per kind, at `/settings/requests`:

| Field | movie | series | anime |
|---|---|---|---|
| `qualityProfileId`, `rootFolder`, `tags` | yes | yes | yes |
| `minimumAvailability` | yes | | |
| `seriesType` (standard, daily, anime), `seasonFolders`, `monitorNewItems` (all, none) | | yes | yes |
| `searchOnApprove` (Seerr's "Enable automatic search") | yes | yes | yes |
| `tagRequests`: add a tag naming the requester | yes | yes | yes |

Anime is a series with TMDB keyword 210024. Music and book defaults are in section 3.13.

Override rule: `mediaType`, conditions `users`, `genres`, `languages`, `keywords` (every filled condition must match;
any value within a condition), results `qualityProfileId`, `rootFolder`, `tags`. Rules without the anime keyword skip
anime series. When several match, the one with most of genre, language and keywords filled wins. Rule tags are added to
the default tags. Values picked by someone with Advanced Requests or Manage Requests beat rules.

### 3.4 Changing a request

| Action | Who | Rules |
|---|---|---|
| View (`GET /request/{id}`) | Owner, Manage Requests or View Requests | |
| Edit (`PUT /request/{id}`) | Manage Requests; or the owner (for a movie also needs Advanced Requests) | Pending only (409). Series must keep at least one season. Changing the owner needs Manage Users or Manage Requests and is charged to the new owner's quota |
| Approve, decline | Manage Requests | Pending only (409) |
| Retry (`POST /request/{id}/retry`) | Manage Requests | Failed only (409); becomes approved |
| Delete | Manage Requests; or the owner while pending | Media status is recalculated |

A declined request does not block a new one. A request completes when everything it asked for is available. A pending
request whose title becomes available by another route is completed without approval. A completed or deleted title can
be requested again.

### 3.5 Quotas

A quota is `limit` and `days`, per kind (movies, series, music, books); per-user values override the global default;
limit 0 or empty means none.

- Movies count requests; series count **seasons**; music counts **albums**; books count **books per format** (both
  formats of one book count two).
- Declined requests and requests with `ignoreQuota` are not counted. With `days` set, only requests created within it.
- Manage Users (and admin) have no limit.
- `GET /api/v1/user/{id}/quota` returns, for `movie`, `tv`, `music` and `book`: `limit`, `days`, `used`, `remaining`,
  `restricted`.

### 3.6 Permissions

`permissions` is Seerr's integer and bit values (`server/lib/permissions.ts`). Admin passes every check.

| Permission | Bit | Allows | Enforced today |
|---|---|---|---|
| Admin | 2 | Everything | yes |
| Manage Users | 8 | Users, quotas, bulk edit | yes |
| Manage Requests | 16 | Approve, edit, delete; Manage slide-over; implies auto-approve (all kinds) | yes |
| Request / Movies / Series | 32 / 262144 / 524288 | Make movie and series requests | yes |
| Auto-Approve / Movies / Series | 128 / 256 / 512 | Own requests approved | yes |
| Advanced Requests | 8192 | Profile, folder, tags | no (#695) |
| View Requests | 16384 | See others' requests | yes |
| Manage / View / Create Issues | 1048576 / 2097152 / 4194304 | Section 3.9 | no (#689) |
| Auto-Request / Movies / Series | 8388608 / 16777216 / 33554432 | Watchlist auto-request | no (#696) |
| View Recently Added | 67108864 | That slider | no (#580) |
| View Watchlist | 134217728 | Others' watchlists | no (#580) |
| Manage / View Blocklist | 268435456 / 1073741824 | Blocklist | yes |

Manage Settings (4), Vote (64) and the 4K bits are stored as given and not offered, as Seerr does not offer the first
two.

Castrarium's own permissions are a second integer, `extraPermissions`, so they never collide with a future Seerr bit
and Seerr clients that rewrite `permissions` do not remove them:

| Permission | Bit | Allows |
|---|---|---|
| Manage library | 1 | The product's Manager ([product.md](product.md)): every library write (add, edit, delete, files, naming actions), search and interactive search, grab, queue actions, manual import, release blocklist, tags. Not settings, users or system |
| Request Music / Auto-Approve Music | 2 / 4 | Artist and album requests |
| Request Books / Auto-Approve Books | 8 / 16 | Author and book requests |

Library pages are readable by any signed-in user; writes need Manage library; settings and system need Admin
([api-and-urls.md](api-and-urls.md) section 2.1). Default for a new install is Request (32) (#579). Only the owner
(user 1) may edit the owner; only an admin may grant Admin or Manage library.

### 3.7 Sign-in

| Method | Rules |
|---|---|
| Local | Email and password; off when `localLogin` is off |
| Plex | Token from plex.tv. The first user becomes owner. Others need access to the owner's server. Unknown accounts are created only when `newPlexLogin` is on |
| Jellyfin, Emby | Username and password against the configured server. The first user must be a server administrator and creates the server settings and API key. `newPlexLogin` applies (#578) |
| Quick Connect | Jellyfin only, not during setup; initiate → poll → authenticate; same new-account rule |
| OIDC | [platform.md](platform.md) |

At least one sign-in method stays enabled. A password of at least 8 characters is required. Changing your own password
needs the current one unless none is set; Manage Users can set another user's. A reset link works once, for 24 hours.
Sessions, rate limits and CSRF are in [platform.md](platform.md); API keys in [api-and-urls.md](api-and-urls.md).
`X-Api-Key` acts as the owner unless `X-API-User` names a user; an unknown value is refused (#592).

Emby keeps its own settings and account columns. Seerr's `jellyfin` routes answer for Emby too when Emby is the
configured server.

### 3.8 Manage slide-over

On a title page, for Manage Requests or Manage library (the issues list also for issue permissions):

| Section | Who | Actions |
|---|---|---|
| Downloads | both | Current queue items with progress |
| Open issues | issue permissions | Links |
| Requests | Manage Requests | Approve, decline, edit, delete |
| Media | Manage Requests; the last two also Manage library | Mark available (series: all seasons), processing, pending, unknown; Clear data (forget requests and status, files untouched); Open in library; Remove from library with files (confirm; the pipeline's removal path) |
| Tautulli | Manage Requests | Plays in past 7 and 30 days and all time, played by, open in Tautulli |

"Mark …" sets `status_override` (section 3.1).

### 3.9 Issues

| Item | Rule |
|---|---|
| Types | 1 video, 2 audio, 3 subtitles, 4 other |
| Status | 1 open, 2 resolved |
| Scope | Movie, or series with optional `problemSeason` and `problemEpisode` (0 = all). Seerr has no music or book issues |
| Create | Manage or Create Issues. First comment is the description. Manage Issues may report for another user |
| View | Manage or View Issues see all; a creator sees their own |
| Comment | Manage Issues, or the creator |
| Edit comment | Author only |
| Delete comment | Author or Manage Issues |
| Resolve, reopen | Manage Issues or the creator |
| Delete issue | Manage Issues; or the creator while it has only the first comment |

Detail page: title, type, season/episode, reporter, comments, resolve/reopen, "play on media server", and with Manage
library a link to interactive search for the title.

### 3.10 Watchlist

- Local: one row per user and title; added or removed from title cards and pages.
- Plex users: their Plex watchlist is shown in place of the local list.
- Sync every 3 minutes, newest 20 items per user with a Plex token, only if the user has an Auto-Request permission and
  has switched on movies or series. An item becomes a request (series: all seasons) unless already auto-requested,
  blocklisted, a movie with any status but unknown/deleted, or a fully available series. Permission, quota and
  duplicate refusals are logged at debug only. Auto-approval follows the user's permissions.

### 3.11 Media servers and metadata

One server type is configured (Plex, Jellyfin or Emby), used for sign-in, availability and links.

| Job (editable schedule) | Default | Does |
|---|---|---|
| Recently-added scan | every 5 min | Record new items seen on the server |
| Full scan | 03:00 daily | All enabled libraries |
| Availability sync | 05:00 daily | Items and seasons gone from the server lose "seen" |
| Plex watchlist sync | every 3 min | Section 3.10 |
| Plex token refresh | 05:00 daily | Keep the owner token valid |
| Blocklisted tags | every 7 days, 01:30 | Replace tag entries atomically (#699) |
| Image cache clean-up | 05:00 daily | |

Movie and series libraries match by TMDB, then TVDB, then IMDb id (Plex GUIDs and agent forms; Jellyfin/Emby provider
ids). Music libraries match by MusicBrainz id, book libraries by ISBN or ASIN. Refreshing the server after an import
belongs to [notifications.md](notifications.md).

**Metadata provider** (Seerr's `metadataSettings`, at `/settings/metadatasource`): `tv` and `anime`, each `tmdb`
(default) or `tvdb`. It chooses the source of the text and artwork on series pages and in the request dialog. The list
of seasons and episodes, and their numbers, always come from the library's TVDB numbering (decision D2), here and in
the Seerr API; TMDB text is joined by the stored episode mapping, never by number. Saving tests each chosen provider and refuses on failure. TVDB uses the user's own key
([series.md](series.md)). A requested season number is therefore a library season number. Season numbers stored by TMDB are converted
through the episode mapping when the series is renumbered; one that cannot be is listed for the user.

### 3.12 Radarr and Sonarr compatibility

Seerr clients see one virtual server per kind, id 0, built from the request defaults.

| Route | Answer |
|---|---|
| `GET /service/radarr`, `/service/sonarr` | `[{id: 0, name: "Castrarium", is4k: false, isDefault: true, activeProfileId, activeDirectory, activeTags, …anime values for sonarr}]` |
| `GET /service/{radarr,sonarr}/0` | `server`, `profiles`, `rootFolders`, `tags` from the library |
| `GET /service/sonarr/lookup/{tmdbId}` | Series lookup results from our metadata |
| `GET /settings/{radarr,sonarr}`, `…/0/profiles`, `PUT …/0`, `POST …/test` | Reads and writes the request defaults |
| `POST /settings/{radarr,sonarr}`, `DELETE …/0` | 400: the library is built in |

### 3.13 Artist, album, author and book requests

Same statuses, approval, retry, events and request list as movies; not already available or openly requested (409).

| | Music ([music.md](music.md)) | Books ([books.md](books.md)) |
|---|---|---|
| Search | MusicBrainz | Hardcover |
| Request | One **album**, or an **artist** with a monitor option | One **book**, or an **author** with a monitor option; `formats`: ebook, audiobook or both |
| Monitor options | All, Future, Missing, Existing, Latest, First, None | The same |
| Body | `mediaType: "music"`, `foreignAlbumId` or `foreignArtistId`, `monitor` | `mediaType: "book"`, `foreignBookId` or `foreignAuthorId`, `monitor`, `formats` |
| Permission | Request Music; Auto-Approve Music | Request Books; Auto-Approve Books |
| Quota, shown before sending | Albums; an artist request counts the albums it would monitor | Books per format; an author request counts what it would monitor |
| Approval | Adds the artist if needed, monitors the albums, searches | Adds the author if needed, monitors each chosen format, searches |
| Defaults | Root folder, quality and metadata profiles, tags, search on approve | The same, per format |
| Status | From files and downloads | Per format |

An artist or author request fixes the albums or books it covers when it is made; releases found later are monitored by
the artist's or author's "new items" setting, not charged to the request. Music and book requests have no issues,
watchlist or blocklist, as Seerr has none.

`/api/v1/request` returns movies and series unless `mediaType` is `music`, `book` or `all`; `/seerr/api/v1` returns
movies and series only, so Seerr clients see only the types they know.

### 3.14 Importing from Seerr

Settings > Import > Seerr (admin). Source: upload `settings.json` with `db.sqlite3`, or give a PostgreSQL connection.
A preview shows counts, how users match and what will be skipped; then the import runs as a command and can be re-run
without making duplicates.

| Seerr | Becomes |
|---|---|
| Users, permissions, quotas, settings | Matched by Plex id, Jellyfin user id, then email, else created. Password hashes are copied. Seerr's owner does not replace ours |
| Requests, seasons, statuses, dates, requester and modifier | Requests, joined to library titles by TMDB id. Open ones are not searched until the admin ticks "fulfil open requests" |
| Issues and comments, watchlists, blocklist, discover sliders | Same records. Push devices are not portable and subscribe again |
| Override rules, Radarr/Sonarr server entries | Rules mapped by profile name and folder path; the default non-4K server becomes the request defaults |
| Main, media server, Tautulli, notification, metadata and job settings | Offered one by one; our existing values are kept unless ticked |
| API key | Offered, so existing tools keep working |

4K requests and sessions are skipped and listed. An import sends no notifications.

## 4. Data

Existing: `user`, `session`, `settings`, `media`, `media_season`, `media_request`, `watchlist_item`,
`discover_slider`, `blocklist` (`internal/db/migrations/0001`–`0009`, `0023`).

| Table | Add |
|---|---|
| `media` | `tvdb_id`, `imdb_id`, `added_at`, `seen_on_server_at`, `server_item_id` (Plex rating key or Jellyfin/Emby id), `status_override`; kinds `music`, `book` with `foreign_type` (artist, album, author, book) and `foreign_id` (no TMDB id) |
| `media_season` | `seen_on_server_at` |
| `media_request` | `quality_profile_id`, `root_folder_id`, `tags int[]`, `series_type`, `is_auto_request bool`, `ignore_quota bool`, `failure_reason`, `monitor_option`, `album_ids text[]`, `book_ids text[]`, `book_formats text[]` |
| `media_request_season` (new, replaces `seasons` JSON) | `request_id`, `season_number`, `status`; unique per pair |
| `user` | `extra_permissions int`, `movie_quota_limit`, `movie_quota_days`, `tv_quota_limit`, `tv_quota_days`, `music_quota_limit`, `music_quota_days`, `book_quota_limit`, `book_quota_days`, `jellyfin_device_id`, `avatar_version`, `watchlist_sync_movies`, `watchlist_sync_tv`, `oidc_issuer`, `oidc_subject` (unique pair) (`jellyfin_*` and `emby_*` account columns exist) |
| `override_rule` (new) | `id`, `media_type`, `users int[]`, `genres int[]`, `languages text[]`, `keywords int[]`, `quality_profile_id`, `root_folder_id`, `tags int[]` |
| `issue` (new) | `id`, `media_id` (cascade), `type`, `status`, `problem_season`, `problem_episode`, `created_by`, `modified_by`, timestamps |
| `issue_comment` (new) | `id`, `issue_id` (cascade), `user_id`, `message`, timestamps |
| `import_map` (new) | `source`, `kind`, `source_id`, `target_id`; unique per first three |
| `settings.data` | `requestDefaults`, `defaultQuotas`, `metadataSettings`, `network` |

A series request is stored with kind `series` (today `tv`); only the Seerr API says `tv`.

Personal notification fields are in [notifications.md](notifications.md). Final column types:
[data-model.md](data-model.md). Media server, Tautulli and account tokens are encrypted ([platform.md](platform.md)).

## 5. API

**The whole Seerr API** (every route and method in Seerr's `seerr-api.yml`, same bodies and `pageInfo` paging with
`take`, `skip`) is served at `/seerr/api/v1`. Our native `/api/v1` is the same Seerr-shaped routes plus our additions;
the URL base goes in front of both when set. The table lists what exists and what to build.

| Area | Present | Build |
|---|---|---|
| Auth | `/auth/me`, `local`, `plex`, `jellyfin`, `emby`, `logout`, `reset-password[/{guid}]` | `jellyfin/quickconnect/{initiate,check,authenticate}` |
| Requests | `GET,POST /request`, `/request/count`, `DELETE /request/{id}`, `POST …/approve`, `…/decline` | `GET,PUT /request/{id}`, `POST …/retry`; count returns `total, movie, tv, music, book, pending, approved, declined, processing, available, completed` |
| Media | `GET /media`, `DELETE /media/{id}` | `POST /media/{id}/{available,partial,processing,pending,unknown}`, `DELETE /media/{id}/file`, `GET /media/{id}/watch_data` |
| Override rules | | `/overrideRule`, `/overrideRule/{id}` |
| Service and server settings | | Section 3.12 |
| Issues | | `/issue`, `/issue/count`, `/issue/{id}`, `…/comment`, `…/{open,resolved}`, `/issueComment/{id}` |
| Users | `/user`, `/user/{id}`, `…/requests`, `…/settings/{main,password,permissions,notifications}` | `PUT /user` (bulk), `import-from-plex`, `import-from-jellyfin`, `…/quota`, `…/watchlist`, `…/watch_data`, `/user/jellyfin/{id}`, `…/settings/linked-accounts/…`, push subscriptions |
| Discover and watchlist | `/discover/{movies,tv,trending,watchlist}`, studio, network, genre sliders | `/discover/{movies,tv}/{upcoming,genre/{id},language/{code}}`, `/discover/keyword/{id}/movies`, `/watchlist` |
| Lookups | `/search`, `/movie/{id}`, `/tv/{id}` and season, `/person`, `/collection`, genres, regions, languages, watch providers | `/network/{id}`, `/certifications/{movie,tv}`, `/movie/{id}/ratings`, `/tv/{id}/ratings`, `/status`, `/status/appdata`, `/backdrops` |
| Blocklist | `/blocklist`, `…/{tmdbId}`, `…/collection/{id}` | Alias `/blacklist` |
| Settings | main, plex, jellyfin, emby, tautulli, discover, metadata, jobs, cache, logs, about, initialize, public | network, `plex/users`, `jellyfin/users`, job cancel and schedule, DNS flush, `metadatas[/test]`, `requests` (request defaults) |
| Import (ours) | | `POST /import/seerr/preview`, `POST /import/seerr` |

## 6. Screens

All lists, badges and progress update live (server-sent events, [platform.md](platform.md)).

| Page | Content and actions |
|---|---|
| `/` | Sliders; users with Manage library can edit them |
| `/discover/movies`, `/discover/tv` and `…/upcoming`, `…/genres`, `…/genre/{id}`, `…/keyword`, `…/language/{code}`, `/discover/movies/studio/{id}`, `/discover/tv/network/{id}`, `/discover/trending`, `/discover/watchlist` | Poster grid, sort, filter panel |
| `/search` | Mixed results: movies, series, people; tabs for music and books |
| `/movie/{id}`, `/tv/{id}` (+ `cast`, `crew`, `recommendations`, `similar`) | Section 2.2; Request, Watchlist, Blocklist, Report issue, Manage |
| `/person/{id}`, `/collection/{id}` | As named |
| Artist, album, author and book pages ([music.md](music.md), [books.md](books.md)) | Request button and status, per format for books |
| Request dialog | Seasons table with status (series), movie list (collection), monitor option and formats (music, books); quota line; Advanced panel; Request, Cancel request, Approve, Decline |
| `/requests` | Rows with poster, status, items, requester, modifier; approve, decline, edit, retry, delete; filters all, pending, approved, completed, processing, failed, available, unavailable, deleted; media type |
| `/issues`, `/issues/{id}` | Filter open/resolved/all; sort added/modified |
| `/blocklist` | Name, type, TMDB id, date, who or which tags; search; filter all/manual/tags; remove |
| `/users` | List, sort, create, import, bulk edit (permissions of both sets, quotas), delete |
| `/profile`, `/profile/watchlist`, `/profile/settings/*`, `/users/{id}` + `requests`, `watchlist`, `settings/{main,password,linked-accounts,permissions,notifications}` | Own or, with Manage Users, another's |
| `/login`, `/login/plex/loading`, `/setup`, `/resetpassword[/{guid}]` | Sign-in and setup |
| `/settings/{users,plex,jellyfin,emby,requests,metadatasource}` | Users and quotas, media servers (with Tautulli), request defaults and override rules, metadata providers |
| `/settings/general` | Seerr's main and network settings among the rest ([platform.md](platform.md)) |
| `/settings/import` | Source, preview, options, progress, report |

Seerr URLs that redirect ([platform.md](platform.md) section 6, [api-and-urls.md](api-and-urls.md) section 5):
`/settings/main`, `/settings/network` → `/settings/general`; `/settings/jobs` → `/system/tasks`; `/settings/logs` →
`/system/events`; `/settings/about` → `/system/status`; `/settings/services` → `/settings/requests`;
`/seerr/settings/metadata` → `/settings/metadatasource` (`/settings/metadata` is the metadata files page).

## 7. Background jobs and events

Jobs: section 3.11, plus the `ImportSeerr` command, run by the scheduler and `command` table in
[platform.md](platform.md). Events consumed: `request.approved` (fulfil), `media.*` and `download.*` (status). Events
added by this area, for notifications: `request.created`, `request.auto_requested`, `request.declined`,
`request.failed`, `request.completed`, `issue.created`, `issue.commented`, `issue.resolved`, `issue.reopened`. They
are written in the same transaction as the change.

## 8. Acceptance tests

| # | Test |
|---|---|
| 1 | A user created on a fresh install can request a movie (#579) |
| 2 | Two concurrent requests for one title give one 201 and one 409, never 500 |
| 3 | A series with season 1 available: requesting all creates only the other seasons; requesting season 1 gives 202 |
| 4 | Movie quota 2 in 7 days: the third gets 403; a declined request frees a slot; Manage Requests can bypass |
| 5 | A series request of 3 seasons with 2 remaining gets 403 |
| 6 | An override rule for a user and genre sets the profile and folder; a manager's explicit choice wins |
| 7 | Approve → library entry, monitored, searched; kill the app after approval and it still happens |
| 8 | Failed request can be retried; only pending requests can be edited or approved (409) |
| 9 | With new sign-in off, unknown Plex, Jellyfin, Emby and Quick Connect accounts get 403 and no row |
| 10 | Every permission has one allowed and one refused route test (#589); Manage library can change the library but not settings or users |
| 11 | Issue: creator reports, manager comments and resolves, creator reopens; a stranger gets 403 |
| 12 | Plex watchlist item becomes one request, once; blocklisted items never do |
| 13 | A title on the media server but not in the library shows available; removed from the server it can be requested |
| 14 | "Mark available" survives the nightly status sweep and is cleared by a file import |
| 15 | Changing locale changes titles; changing region changes discover results; each hide option works on full pages |
| 16 | Every route in `seerr-api.yml` answers under `/seerr/api/v1`; a Seerr mobile client sends a request with `serverId` 0 and `languageProfileId`, and it succeeds |
| 17 | A reset link works at 23 hours and fails after 24 or on second use |
| 18 | Album, artist, book and author requests are approved, searched and reported available; a book in both formats is reported per format; over quota is refused |
| 19 | Import of a sample Seerr database (SQLite and PostgreSQL) keeps users signing in and counts match; a second run adds nothing |
| 20 | With TVDB chosen for anime, the request dialog lists TVDB seasons and the right seasons are monitored |
| 21 | Every URL in section 6, and every redirect, lands on its page signed in |

## 9. To decide or verify

User decisions: none.

Verify before building: the TVDB access route ([series.md](series.md)) and Hardcover's answer on pasted tokens
([books.md](books.md)).
