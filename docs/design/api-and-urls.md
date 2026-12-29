# API and source URLs

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · URL review: [#703](https://github.com/Fouchger/Castrarium/issues/703)

## 1. Purpose and sources

The rules every route follows, where each route group is designed, and how every page, feed and API address of a
source application keeps working.

| Read | Where |
|---|---|
| Today's routes and pages | `internal/httpapi/server.go`, `profile_handlers.go`, `internal/auth/auth.go`, `web/src/pages` |
| Sonarr, Radarr, Prowlarr, Lidarr, Readarr | UI: `frontend/src/App/AppRoutes.{tsx,js}`. API: `[V*ApiController]`, `[V*FeedController]` and `openapi.json` in `src/*.Api.V*`; Prowlarr `NewznabController.cs`; Sonarr `ApiKeyAuthenticationHandler.cs` |
| Seerr | `src/pages`, `server/index.ts`, `server/routes/index.ts` |
| Bazarr | `frontend/src/Router/index.tsx`, `bazarr/api/` |
| autobrr, cross-seed | `web/src/routes.tsx`, `internal/http/`; `webui/src`, `cross-seed/src/routes/baseApi.ts` |
| qbit_manage, Jackett | `modules/web_api.py`, `modules/auth.py`; `Jackett.Server/Controllers` |

Commits are in the [index](README.md). Nothing was run.

## 2. Native API conventions

Castrarium's screens use one native API, `/api/v1`. Resources that are Seerr's keep Seerr's shapes. Outside tools
use section 6, which translates to the same services.

| Subject | Rule |
|---|---|
| Format | JSON, camelCase; times RFC 3339 UTC; dates `yyyy-MM-dd`; sizes in bytes |
| Ids | Integers in every table an API exposes; MusicBrainz and Hardcover ids are separate fields, or the path id where the area says so. Never a client file path where an id will do |
| Create, update, delete | `POST` 201 with the resource; `PUT` replaces the editable fields, 200; `DELETE` 204; `…/editor` for bulk |
| Long work | A command ([platform](platform.md) 3.4): 201 with the command; progress by `GET /command/{id}` and the event stream. There is one queue; an area route such as `POST /movies/commands` adds to it |
| Live updates | `GET /api/v1/events/stream`, server-sent events ([platform](platform.md) 3.7) |
| Media filter | Lists covering several media types take `type=movie\|series\|music\|book`; omitted means all |
| Body limit | Every route; uploads set a larger one |
| Unknown `/api/…` path | 404 JSON, never the web page (today it falls through) |

### 2.1 Authentication

| Caller | How | Acts as |
|---|---|---|
| Browser | Cookie `castrarium.sid` (local, media server or OIDC sign-in) | The signed-in user |
| Script or app | `X-Api-Key` | The owner, or the user in `X-API-User`; an unknown value is 403 (#592) |
| Source-shaped API, feed, download | The source's own header or query (section 6.1) | The key's user |
| Grabber | `X-Api-Key` on `release/push` | App |
| Public | `/ping`, `/status`, `/settings/public`, `/backdrops`, sign-in, reset, setup | |

**API keys** are a table: name, hash, owner, scope (`all`, one application base, or `feed`: read Torznab feeds and download
their links, nothing else, optionally for listed indexers), last used. The owner's main key
is one row; more can be added and revoked, as autobrr allows. An old key from a source application can be entered as
an added key, so tools keep their key.

CSRF, rate limits and constant-time comparison: [platform](platform.md) 3.16. Each route declares its permission; a
test fails for one that does not (#589). Permissions: [requests-and-users](requests-and-users.md) 3.6. "Write" below
means the **Manage library** permission; settings and system need Admin.

### 2.2 Errors

`{"status": 409, "message": "…", "errors": [{"field": "path", "message": "…"}]}`; `errors` only for validation.
`message` is redacted. Today `internal/auth` answers `{"status","error"}`: change it to `message`. Source-shaped
routes answer in the source's error shape instead.

| Code | Meaning |
|---|---|
| 202 | Accepted, nothing to do (Seerr's request case) |
| 400 | Invalid input |
| 403 | Not signed in or not allowed (Seerr's behaviour) |
| 404 | No such resource |
| 409 | Duplicate or wrong state |
| 429 | Limited; `Retry-After` set |
| 502 | An outside service failed |
| 503 | Maintenance (restore) or database down |

### 2.3 Paging

| Family | Query | Response |
|---|---|---|
| Seerr resources (requests, users, media, issues, title blocklist, watchlist) | `take`, `skip`, `filter`, `sort` | `{pageInfo:{pages,pageSize,results,page}, results:[]}` |
| Activity, wanted, logs, release log, exclusions | `page`, `pageSize` (max 250), `sortKey`, `sortDirection`, filters | `{page,pageSize,sortKey,sortDirection,totalRecords,records:[]}` |
| TMDB pass-through | `page`, `language` | `{page,totalPages,totalResults,results}` |
| Library indexes, small settings lists | none | array; the screen virtualises (#710) |

## 3. Route groups

All under `/api/v1`. State: **Have**, **Partial**, **Build**. The owner document holds the detail.

| Group | Permission | State | Owner |
|---|---|---|---|
| `/auth/*`, `/setup` | Public, signed in | Partial | [requests-and-users](requests-and-users.md) |
| `/user/*` | Own, or Manage Users | Partial | [requests-and-users](requests-and-users.md); push and agent settings in [notifications](notifications.md) |
| `/request`, `/media`, `/watchlist`, `/issue`, `/issueComment`, `/blocklist` (titles), `/overrideRule`, `/service` | Per permission | Partial | [requests-and-users](requests-and-users.md) |
| `/search`, `/discover/*`, `/movie/{tmdbId}`, `/tv/{tmdbId}`, `/person`, `/collection`, genre, studio, keyword, provider lookups | Signed in | Partial | [requests-and-users](requests-and-users.md) |
| `/movies/*`, `/collections`, `/manualimport`, `/libraryimport/*`, `/rootfolder`, `/tag`, `/importlist`, `/exclusions`, `/metadata`, `/autotagging`, `/customfilter` | Read signed in; write | Partial | [movies](movies.md) |
| `/series/*`, `/libraryimport/series/*`, `/wanted/episodes/*` | as movies | Partial | [series](series.md) |
| `/wanted/missing`, `/wanted/cutoffunmet`, `/calendar` | Signed in | Partial | [movies](movies.md), [series](series.md) |
| `/queue`, `/history`, `/releaseblocklist` | Write | Partial | [download-pipeline](download-pipeline.md); section 3.1 |
| `/release/push`, `/release/add` | App key | Build | [download-pipeline](download-pipeline.md) (#760), [grabber](grabber.md) |
| `/import/seerr/preview`, `/import/seerr` | Admin | Build | [requests-and-users](requests-and-users.md), section 3.14 |
| `/qualityprofile`, `/delayprofile`, `/releaseprofile` | Read signed in; write Admin | Partial | [profiles](profiles.md) |
| `/customformat`, `/qualitydefinition`, `/language`, `/parse` | Admin | Build | [profiles](profiles.md) (#615, #745) |
| `/indexer/*`, `/indexerproxy/*` | Admin; feed and download by key | Partial | [indexers](indexers.md) |
| `/grabber/*`, `/crossseed/*`, `/seeding/*` | Admin | Build | [grabber](grabber.md). Replaces `/settings/grabber/*` |
| `/settings/notifications/*`, `/settings/connect/*` | Admin | Partial | [notifications](notifications.md) |
| `/system/*` (status, task, backup, restart, shutdown), `/health`, `/diskspace`, `/command`, `/log/*`, `/update`, `/events/stream`, `/containers/*`, `/downloaders/*` (settings, remote path mappings), `/settings/{general,ui,dockerhub,filesystem,externalmounts}` | Admin | Partial | [platform](platform.md) |
| `/settings/{main,users,plex,jellyfin,emby,tautulli,discover,metadatas,requests,jobs,cache,logs,about,initialize}` | Admin | Partial | [requests-and-users](requests-and-users.md), [platform](platform.md) |
| `/settings/{mediamanagement,naming}` | Admin | Have | [movies](movies.md), [series](series.md) |
| `/settings/indexers` | Admin | Build | Section 3.1 |
| `/plugin` (CRUD, `test`) | Admin | Build | [music](music.md) 3.7 |
| `/statistics` | Signed in | Build | [frontend](frontend.md) |
| `/subtitles/*` | Read signed in; write | Build | [subtitles](subtitles.md) |
| `/music/*` | Read signed in; write | Build | [music](music.md) |
| `/books/*` | Read signed in; write | Build | [books](books.md) |
| `/apikey` | Admin | Build | Section 2.1 |
| `/imageproxy/{provider}/*`, `/avatarproxy/*` (no `/api`) | Public image | Partial | [requests-and-users](requests-and-users.md) |
| `/webui/*` (qBittorrent's own screens) | Admin | Have | [platform](platform.md) |

### 3.1 Routes no area document lists

Behaviour is Sonarr's; screens are in [frontend](frontend.md).

| Route | Does |
|---|---|
| `GET /queue` (paged; `type`, `status`, `protocol`, ids), `/queue/details`, `/queue/status` | Downloads with state and messages; per title; badge counts |
| `DELETE /queue/{id}`, `/queue/bulk` (`removeFromClient`, `blocklist`, `skipRedownload`, `changeCategory`) | Remove, under the pipeline's safety rules |
| `POST /queue/grab/{id}`, `/queue/grab/bulk` | Grab a pending release now |
| `POST /queue/{id}/adopt` (`type`, title or episode ids) | Adopt an unmanaged (`media_type = none`) download into a title |
| `GET /history` (paged; `eventType`, ids), `/history/since`, `POST /history/failed/{id}` | History; mark failed |
| `GET /releaseblocklist`, `DELETE /releaseblocklist/{id}`, `/bulk` | Releases never to grab again. `/blocklist` is Seerr's title list |
| `GET,PUT /settings/indexers` | `minimumAge`, `retention`, `maximumSize`, `rssSyncInterval`, and for movies `preferIndexerFlags`, `allowHardcodedSubs`, `whitelistedHardcodedSubs` ([profiles](profiles.md)); `retention` is stored for API parity and has no effect without Usenet |
| `GET,PUT /customfilter/{id}`, `GET /language`, `GET /parse?title=` | Saved filters; languages; test a release name |

## 4. Source URLs: the rule

**A link or client that worked against a source application works here** (CLAUDE.md, [product](product.md) 5).

Several sources use the same path for different things, so there are two layers:

1. **Application base (exact).** Each source's pages, API and feeds work under its own base: `/seerr`, `/sonarr`,
   `/radarr`, `/prowlarr`, `/lidarr`, `/readarr`, `/readarr/audiobook`, `/bazarr`, `/autobrr`, `/cross-seed`, `/qbit-manage`, `/jackett`.
   An outside tool sets it as the URL base. A user moving over points the old host name at it
   (`radarr.example.com/x` → `castrarium/radarr/x`).
2. **Root.** A path without a base works where only one source uses it, or where all mean the same. Where they
   differ, section 5.1 decides.

Rules:

- One route table in Go (`internal/httpapi/sourceurls.go`), checked before a request reaches Next.js. #703 suggests
  `redirects()` in `next.config.mjs`; some rows need a database lookup and APIs and feeds are served by Go, so the
  table stays in one place.
- Page URLs answer 302 and keep the query string. API, feed and download URLs are served directly, never redirected.
- Under `CASTRARIUM_URL_BASE` the application bases follow it.
- A signed-out visitor signs in and lands on the URL asked for.
- Unknown pages get a styled 404.

**Ids.** Source links mostly carry public ids, which we store: title slugs (Sonarr), TMDB ids (Radarr, Seerr), MusicBrainz
ids (Lidarr), Goodreads ids (Readarr). Source-shaped APIs hand out our numeric ids. The Seerr importer
keeps user and request ids when they are free. There is no importer for Sonarr or Radarr databases: films and series
move over by Library Import and get new numeric ids, so links by slug or TMDB id keep working and outside tools
resync.

## 5. Page URL mapping

"Same" means the path exists here with the same meaning.

### 5.1 Collisions

| Path | Used by | At the root | Under the base |
|---|---|---|---|
| `/` | All | Seerr's Discover | `/sonarr`, `/bazarr` → `/series`; `/radarr` → `/movies`; `/prowlarr`, `/jackett` → `/indexers`; `/lidarr` → `/music`; `/readarr` → `/books`; `/autobrr` → `/downloaders/grabber`; `/qbit-manage` → `/downloaders/seeding`; `/cross-seed` → `/downloaders/grabber/cross-seed` |
| `/movie/{id}` | Seerr, Radarr (`titleSlug` is the TMDB id) | Seerr's title page, with **Open in library** when we have the film | `/radarr/movie/{tmdbId}` → `/movies/{id}`; the title page when not in the library |
| `/add/new` | Sonarr, Radarr | **Add New** with a tab per media type; `?term=` kept | `/sonarr/…` → `/series/add`; `/radarr/…` → `/movies/add` |
| `/add/search` | Lidarr, Readarr | Same page | `/lidarr/…` → `/music/add`; `/readarr/…` → `/books/add` |
| `/add/import` | Sonarr, Radarr | **Library Import**: root folders of every type | `/sonarr/…` → `/series/libraryimport`; `/radarr/…` → `/movies/libraryimport` |
| `/add/import/{rootFolderId}` | Sonarr | The import screen for that folder's type | |
| `/series/{x}` | Sonarr, Bazarr | Digits: our series id. Otherwise a stored title slug | `/sonarr/series/{slug}` always reads a slug (a show can be called `1923`); `/bazarr/series/{id}` is our id |
| `/movies/{x}` | Bazarr | Our movie id | `/bazarr/movies/{id}` is the same id |
| `/books` | Readarr (book index) | Our author index | `/readarr/books` → `/books/all` |
| `/search` | Seerr, Prowlarr | Seerr's search | `/prowlarr/search` → `/indexers/search` |
| `/settings/indexers` | *arrs, Prowlarr (proxies), autobrr | Indexer options | `/prowlarr/…` → `/indexers/proxies`; `/autobrr/…` → `/downloaders/grabber/networks` |
| `/settings/downloadclients` | *arrs, Prowlarr | `/downloaders/qbittorrent` | `/prowlarr/…` → `/indexers/settings` |
| `/settings/metadata` | Sonarr, Radarr, Lidarr, Readarr (metadata files), Seerr (providers) | Metadata files | `/seerr/settings/metadata` → `/settings/metadatasource` |
| `/settings/general`, `/settings` | *arrs, Seerr, Bazarr, cross-seed | Castrarium's pages | |
| `/logs`, `/releases` | autobrr, cross-seed | `/system/logs/files`; `/downloaders/grabber/releases` | |
| `/blocklist`, `/activity/blocklist` | Seerr titles; *arr releases | Two different pages | |

### 5.2 Seerr

| Seerr URL | Castrarium | State |
|---|---|---|
| `/`, `/search`, `/movie/{id}`, `/tv/{id}` (+ `cast`, `crew`, `recommendations`, `similar`), `/person/{id}`, `/collection/{id}` | Same | Have |
| `/discover/movies`, `/discover/tv`, `…/genres`, `/discover/movies/studio/{id}`, `/discover/tv/network/{id}`, `/discover/trending`, `/discover/watchlist` | Same | Have |
| `/discover/{movies,tv}/upcoming`, `…/genre/{id}`, `…/keyword`, `…/language/{code}` | Same | Build (#741) |
| `/requests`, `/blocklist`, `/users`, `/users/{id}`, `…/requests`, `…/settings/*`, `/profile`, `/profile/settings/*`, `/login`, `/login/plex/loading`, `/setup`, `/resetpassword[/{guid}]` | Same | Have |
| `/issues`, `/issues/{id}`, `/profile/watchlist`, `/users/{id}/watchlist` | Same | Build (#689, #741) |
| `/settings/users`, `/settings/plex`, `/settings/jellyfin`, `/settings/notifications/*` | Same | Have |
| `/settings/main`, `/settings/network` | `/settings/general` | Build |
| `/settings/services` | `/settings/requests` | Build |
| `/settings/jobs`, `/settings/logs`, `/settings/about` | `/system/tasks`, `/system/events`, `/system/status` | Pages Have; redirect Build |
| `/api-docs` | OpenAPI page for the APIs | Build |

### 5.3 Sonarr, Radarr, Lidarr, Readarr

Under a base, shared pages get the media filter (`/radarr/activity/queue` → `/activity/queue?type=movie`).

| Source URL | Castrarium | State |
|---|---|---|
| `/calendar`, `/activity/queue`, `/activity/history`, `/wanted/missing` | Same | Have |
| `/activity/blocklist` | Same | Build |
| `/wanted/cutoffunmet` | Same; `/wanted/cutoff-unmet` and `/wanted/episodes-*` redirect to the shared pages | Build |
| `/settings`, `/settings/{mediamanagement,profiles,connect,metadata,ui}` | Same | Have |
| `/settings/{quality,customformats,indexers,importlists,metadatasource,tags,general}` | Same | Build |
| `/settings/downloadclients` | `/downloaders/qbittorrent` | Build |
| `/settings/development` (Readarr) | `/settings/general` | Build |
| `/system/{status,tasks,backups,updates,events,logs/files,logs/files/update}` | Same | Build (#740) |
| `/system/backup` (Radarr, Prowlarr, Lidarr, Readarr) | `/system/backups` | Build |
| `/system/plugins` (Lidarr) | `/system/plugins` | Build |
| `/statistics` (Sonarr, Lidarr) | `/statistics` | Build |
| Sonarr `/series` | Same | Have |
| Sonarr `/series/{titleSlug}`, `/series/{titleSlug}/{seriesId}` | `/series/{id}` | Build (#706) |
| Sonarr `/serieseditor`, `/seasonpass` | `/series` in select mode | Build |
| Radarr `/add/discover`, `/collections` | `/movies/discover`, `/movies/collections` | Build |
| Lidarr `/artist/{mbid}`, `/album/{mbid}` | `/music/artist/{mbid}`, `/music/album/{mbid}` | Build |
| Lidarr `/artisteditor`, `/albumstudio`, `/unmapped` | `/music/editor`, `/music/studio`, `/music/unmapped` | Build |
| Readarr `/authors`, `/books`, `/shelf`, `/unmapped` | `/books`, `/books/all`, `/books/shelf`, `/books/unmapped` | Build |
| Readarr `/author/{slug}`, `/book/{slug}` | By stored old id ([books](books.md)); else `/books/add` search | Build |

At the root, `/artisteditor`, `/albumstudio`, `/authors` and `/shelf` are unique and redirect too; `/unmapped` goes
to music, or to books when music is off.

### 5.4 Prowlarr, autobrr, Bazarr, cross-seed, qbit_manage, Jackett

| Source URL | Castrarium | State |
|---|---|---|
| Prowlarr `/indexers/stats` | Same | Have |
| Prowlarr `/history`, `/search`, `/settings/indexers` | `/indexers/history`, `/indexers/search`, `/indexers/proxies` | Pages Have |
| Prowlarr `/settings/applications` | `/indexers/applications` | Build |
| Prowlarr `/settings/downloadclients` | `/indexers/settings` | Build |
| Prowlarr `/settings/development` | `/settings/general` (Development section) | Build |
| autobrr `/filters`, `/filters/{id}/…` (`movies-tv`, `music`, `books`, `advanced`, `external`, `actions`, `notifications`), `/releases` | `/downloaders/grabber/filters…`, `…/releases` | Build |
| autobrr `/settings/{irc,indexers,matrix}` | `…/grabber/networks` | Build |
| autobrr `/settings/{releases,lists,feeds}` | `…/grabber/releases`, `…/lists`, `…/feeds` | Build |
| autobrr `/settings/{clients,proxies,api}` | `/downloaders/qbittorrent`, `…/grabber/settings`, `…/grabber/settings` | Build |
| autobrr `/settings`, `/settings/{application,account,logs,notifications}`, `/logs`, `/onboard` | `/settings/general`, `/settings/general`, `/profile/settings/main`, `/settings/general`, `/settings/connect`, `/system/logs/files`, `/setup` | Build |
| Bazarr `/wanted/{series,movies}` | `/wanted/subtitles?type=` | Build |
| Bazarr `/history/{series,movies}`, `/history/stats` | `/activity/subtitles?type=`, `/system/statistics/subtitles` | Build |
| Bazarr `/blacklist/{series,movies}` | `/activity/subtitles/blocklist?type=` | Build |
| Bazarr `/settings/{languages,providers,subtitles}` and sub-pages | `/settings/subtitles?tab=` | Build |
| Bazarr `/settings/{sonarr,radarr,plex,jellyfin}` (also under `library`, `integrations`) | `/settings/mediamanagement`, `/settings/mediamanagement`, `/settings/plex`, `/settings/jellyfin` | Build |
| Bazarr `/settings/{notifications,general,ui,scheduler,maintenance}` (also under `application`) | `/settings/connect`, `/settings/general`, `/settings/ui`, `/system/tasks`, `/system/backups` | Build |
| Bazarr `/system/{tasks,logs,providers,backup,status,releases,announcements}` | `/system/tasks`, `/system/events`, `/system/subtitle-providers`, `/system/backups`, `/system/status`, `/system/updates`, `/system/updates` | Build |
| cross-seed `/`, `/library`, `/jobs`, `/logs`, `/settings/*` | `…/grabber/cross-seed`, `…/cross-seed`, `/system/tasks`, `/system/logs/files`, `…/cross-seed` (trackers: `/indexers`) | Build |
| qbit_manage `/` | `/downloaders/seeding` | Build |
| Jackett `/UI/Dashboard`, `/UI/Login` | `/indexers`, `/login` | Build |

## 6. Source-shaped APIs

Every source's API is served with its upstream paths, parameters, payloads, status codes and authentication, as at
the pinned commit. The code is `internal/compat/<application>`: translation only, calling the same services as the
native API, with no rules of its own.

### 6.1 Bases

| Base | API of | Key accepted as | Also at the root |
|---|---|---|---|
| `/sonarr/api/v3`, `/sonarr/api/v5` | Sonarr | `X-Api-Key`, `apikey`, `Authorization: Bearer` | `/api/v5/*`; `/api/v3/{series,episode,episodefile,seasonpass,languageprofile}` |
| `/radarr/api/v3` | Radarr | as Sonarr | `/api/v3/{movie,moviefile,collection,credit,alttitle,exclusions,extrafile,importlist/movie}` |
| `/prowlarr/api/v1` | Prowlarr | as Sonarr | `/api/v1/applications`, `/api/v1/appprofile` |
| `/lidarr/api/v1` | Lidarr | as Sonarr | `/api/v1/{artist,album,albumstudio,track,trackfile}` |
| `/readarr/api/v1` | Readarr, ebooks | as Sonarr | `/api/v1/{author,book,bookfile,edition,bookshelf}` |
| `/readarr/audiobook/api/v1` | Readarr, audiobooks ([books](books.md) 5.2) | as Sonarr | none |
| `/seerr/api/v1` | Seerr | `X-Api-Key`, `X-API-User` | All of `/api/v1` (the native API is Seerr-shaped) |
| `/bazarr/api` | Bazarr | `X-API-KEY`, `apikey` (query or form) | `/api/{movies,series,episodes,providers,subtitles,badges,history,files,system,webhooks,plex,jellyfin}` |
| `/autobrr/api` | autobrr | `X-API-Token`, `apikey` | `/api/{filters,irc,release,indexer,keys,feeds,lists,notification,proxy,actions,downloaders,config,logs,updates,alerts,matrix,healthz,auth,webhook/lists}` |
| `/cross-seed/api` | cross-seed | `X-Api-Key`, `apikey` | `/api/{announce,job,webhook,status,ping}` |
| `/qbit-manage/api` | qbit_manage | `X-API-Key` | none |
| `/jackett/api/v2.0` | Jackett | `apikey` | `/api/v2.0/*`, `/dl/{id}`, `/bh/{id}`, `/img/{id}` |

`release/push` means the same everywhere, so `/api/v3/release/push` and `/api/v1/release/push` answer at the root,
choosing the media type from the release name (a base fixes it).

### 6.2 What is behind them

| API | Coverage | Mapping notes |
|---|---|---|
| Sonarr v3, v5; Radarr v3; Lidarr v1; Readarr v1 | Every controller in the pinned `openapi.json`, reads and writes: library, lookup, files, queue, history, blocklist, wanted, calendar, commands, profiles, custom formats, quality, tags, import lists, notification, indexer, download client, metadata, config, system, log, backup, update | Our one tag and profile list is filtered by media type. Indexers appear as the source's Torznab settings. Download client lists hold the one qBittorrent; adding another type is 400. Usenet fields are present and empty. `update` lists Castrarium releases |
| Prowlarr v1 | Indexers, search, stats, history, proxies, applications, app profiles, download client, notification, tag, filters, commands, config, health, log, system | [indexers](indexers.md) |
| Seerr v1 | All routes, plus `/service/{radarr,sonarr}` answering as one server, id 0 | [requests-and-users](requests-and-users.md) |
| Bazarr | All namespaces in `bazarr/api/`; announcements answer an empty list | [subtitles](subtitles.md) 5.2; `sonarrSeriesId`, `sonarrEpisodeId`, `radarrId` are our ids |
| autobrr | All handlers in `internal/http/`; `downloaders` holds the one qBittorrent | [grabber](grabber.md) |
| cross-seed | `webhook`, `announce`, `job`, `status`, `ping` | [grabber](grabber.md) |
| qbit_manage | `run-command`, `configs*` (seeding settings read and written as its YAML), `scheduler`, `schedule`, `logs`, `log_files`, `version`, `health*`, `security*` (answers from our auth; writes refused with the reason), `system/force-reset` (aborts stuck maintenance commands) | [grabber](grabber.md) |
| Jackett v2.0 | `indexers`, `indexers/{id}/results[/torznab[/api],/potato]`, indexer `config` and `test`, `server/*`, `dl`, `bh`, `img` | `{id}` is the definition id |

SignalR is served at `/signalr/messages` and `/{base}/signalr/messages` for the Sonarr, Radarr, Lidarr, Readarr and
Prowlarr bases, with upstream resource names and payloads, fed from the same messages as the event stream
([platform](platform.md) 3.7).

### 6.3 Feeds, downloads, health

| URL (also under the base) | From | Serves | State |
|---|---|---|---|
| `/feed/v3/calendar/Sonarr.ics`, `/feed/v5/calendar/Sonarr.ics`, `/feed/v3/calendar/Radarr.ics` | Sonarr, Radarr | iCal ([series](series.md), [movies](movies.md)) | Build (#622) |
| `/feed/v1/calendar/Lidarr.ics`, `/feed/v1/calendar/Readarr.ics` | Lidarr, Readarr | iCal | Build |
| `/{id}/api`, `/{id}/download`, `/api/v1/indexer/{id}/newznab[/api]`, `/api/v1/indexer/{id}/download` | Prowlarr | Torznab ([indexers](indexers.md)). `{id}` is digits, so no page collides | Partial |
| `/torznab/api` (Grabber port), `/grabber/torznab/api` | Castrarium | All indexers ([grabber](grabber.md)) | Partial |
| `/flaresolverr/{token}/v1` | FlareSolverr shape | Our solver for outside apps; off by default ([indexers](indexers.md) 3.6) | Build |
| `/ping` | All | `{"status":"OK"}` | Build (#559) |

## 7. Acceptance tests

| # | Test |
|---|---|
| 1 | A table test walks every upstream UI route (path patterns with sample ids) under its base: each renders or redirects to a rendered page; none is 404 |
| 2 | Every row of 5.1 at the root goes where the table says, keeping the query string |
| 3 | `/radarr/movie/{tmdbId}` opens the library film when present and the title page when not; `/sonarr/series/{slug}` opens the series added by Library Import |
| 4 | A series whose slug is all digits opens through `/sonarr/series/{slug}` |
| 5 | Signed out, a deep source URL lands on that page after sign-in |
| 6 | Each source API's responses validate against its `openapi.json` or recorded upstream fixtures |
| 7 | Real clients set to a base complete their main flow: autobrr push to Sonarr and Radarr, Bazarr-client read, a Prowlarr application sync, a Torznab search through Jackett URLs, a calendar subscription |
| 8 | An unknown `/api/…` path returns 404 JSON |
| 9 | Each route has a declared permission with one allowed and one refused test; a scoped key is refused on another base |
| 10 | Tests 1 to 9 pass with a URL base set |

## 8. Open decisions

None.

**To verify before building:** that each outside tool we name in test 7 accepts a URL base; which tools use SignalR.
