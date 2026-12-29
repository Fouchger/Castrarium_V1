# Design: indexers, definitions and the Cloudflare solver

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#640](https://github.com/Fouchger/Castrarium/issues/640) · Owner: Developer 2

## 1. Purpose, sources, status

Find releases on torrent sites and serve them to Castrarium and to other applications.

| Part | Source | Commit |
|---|---|---|
| Management, search, limits, back-off, history, stats, app sync, Prowlarr API | Prowlarr | `3b8f0d5` |
| Definitions, native indexers, aggregate search, Jackett API | Jackett | `59804b1` |
| Native indexers found only in Prowlarr (`Indexers/Definitions`) | Prowlarr | `3b8f0d5` |
| Cloudflare solver | Our own, keeping the FlareSolverr `/v1` shape | none |

Today: `internal/{indexers,cardigann,indexerproxy,cfsolver}`, `cfsolver-py/`, `web/src/pages/indexers/` give
management screens, a partial definition engine and a solver. The design below is the target; the state column
says how far we are.

Torrent only. Qualities, matching and rules belong to the [decision engine](decision-engine.md); grabbing to the
[pipeline](download-pipeline.md).

## 2. Features

`Have` means present; it has not all been tested against upstream. Phases are in section 3.10.

### Indexers

| Feature | State | Issue |
|---|---|---|
| Add, edit, delete, enable, priority, tags, bulk edit and delete | Have | |
| Add all public indexers that pass a test (Castrarium's own, #465) | Have | |
| Test one, test all, test unsaved settings | Partial (Torznab test is weak) | #653 |
| Unique name; reference by id | Build | #725 |
| Jackett definitions, unchanged, full format | Partial | #647, #651 |
| Definition updates and custom definitions | Build | #648 |
| Every native torrent indexer of Jackett and Prowlarr | Build | none |
| Generic Torznab client with presets: caps, paging, errors | Partial | #653 |
| Generic torrent RSS indexer; TorrentPotato indexer | Build | none |
| Indexer info panel | Partial | none |
| Choose or enter a site URL | Build | #648 |
| Sync profiles: RSS, automatic, interactive, minimum seeders | Partial | none |
| Seed ratio, seed time, season pack seed time, prefer magnet | Partial | none |
| Redirect instead of fetching | Build | #650 |
| Query limit, grab limit, per hour or day; query timeout | Build | #641, #646 |
| VIP expiry date and warnings | Build | none |
| CAPTCHA login solved by a person | Have | #660 |
| Download client settings (category, category mappings, priority, initial state, order, layout) | Partial | none |
| Usenet and NZB indexers | Not doing: no Usenet | #654 |
| Other download clients | Not doing: qBittorrent only | |

### Search, history, stats, health

| Feature | State | Issue |
|---|---|---|
| Manual search across chosen indexers and categories | Have | |
| Search types with `{Season:..}`-style fields | Partial | #649 |
| Parallel search with a deadline per indexer | Build | #646 |
| Result table: sort, filter, custom filters | Partial | none |
| Grab one or many; override match; download the file | Partial (one) | #602, #650 |
| Aggregate search with filter expressions (Jackett) | Build | none |
| Result cache (Jackett) | Build | none |
| Indexer flags | Partial | none |
| History: queries, RSS, sign-ins, grabs, details, clear, clean-up | Partial | #662 |
| Stats by indexer, host and user agent | Partial | #662 |
| Failure back-off and health checks | Build | #642 |
| Notifications on grab and health | Build: [notifications](notifications.md) | |

### Protocol, proxies, outside applications

| Feature | State | Issue |
|---|---|---|
| Per-indexer Torznab feed with download proxy links | Partial | #650 |
| RSS sync of recent releases | Build | #598 |
| Indexer proxies HTTP, SOCKS5 | Have; not on every grab path | #645 |
| Indexer proxy SOCKS4; external FlareSolverr | Build | none |
| Application sync to outside applications | Build | none |
| Prowlarr API | Build | none |
| Jackett API, including TorrentPotato and blackhole | Build | none |
| FlareSolverr API for outside applications | Build | none |

Logs, tasks, backups, tags, UI settings, sign-in, the outbound proxy and updates: [platform](platform.md).
Both upstream self-updaters are replaced by ours.

## 3. Behaviour

### 3.1 One search path

Every query (automatic, RSS, interactive, feeds and APIs, test, cross-seed) goes through one function in
`internal/indexers`, used by `app` and `worker`. The Grabber uses the app's Torznab feed, not the package.

In order:

1. Skip if disabled, or the sync profile does not allow this kind of use.
2. Skip if `disabled_till` is in the future. A test from the UI ignores this.
3. Skip if the query limit is reached.
4. Skip if none of the wanted categories is in its capabilities.
5. Return the cached result if caching is on and the same query is younger than the cache time (default 2100 s,
   at most 1000 results per indexer, as Jackett). Tests and RSS sync skip the cache. The cache lives in Redis.
6. Wait for the definition's `requestDelay`, shared by all processes through Redis.
7. Reuse stored cookies; sign in only if missing, expired or a login page comes back.
8. Send through the indexer's proxy and, when needed, a solver.
9. Parse. A challenge page, login page, unreadable body or Torznab `<error>` is a **failure**, never an empty
   success (#644).
10. Record one history row per HTTP query and the success or failure in the status.

Indexers are searched in parallel, each with its own deadline (`query_timeout`, 10 to 300 s; 60 s when unset).
The screen shows results as they arrive. One failure never fails the search. Results are filtered by category,
age and size and de-duplicated by guid, keeping the better priority. Grab ordering is
[decision engine](decision-engine.md) section 7.

### 3.2 Failure back-off

Port `ProviderStatusServiceBase` and `EscalationBackOff`.

| Level | 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 |
|---|---|---|---|---|---|---|---|---|---|---|
| Disabled for | 0 | 1 min | 5 min | 15 min | 30 min | 1 h | 3 h | 6 h | 12 h | 24 h |

- A failure raises the level by one and sets `disabled_till`. A success lowers it by one and clears it.
- A connection failure (DNS, refused, timeout) does not escalate beyond the current level.
- `429` with `Retry-After` raises the level until the period is at least that long.
- In the first 15 minutes after start-up: no escalation, and at most 5 minutes disabled.
- While the VPN or the solver is down, failures that need it do not count against the indexer.

### 3.3 Limits

Counted from history over the last 1 or 24 hours, so restarts and both processes agree. Queries and RSS count
against `query_limit`, grabs against `grab_limit`. At the limit a search skips the indexer, and feeds answer `429`
with `Retry-After` and a Newznab error document. History clean-up keeps at least 48 hours.

### 3.4 Grabs and downloads

**Fetching** goes through one function (pipeline 5.1 step 3): the indexer's session, proxy, solver clearance and
user agent; follow redirects, including to a magnet; only the indexer's own hosts get cookies or keys (#657,
#672); the response must be a torrent or magnet. A definition's `download` block (`selectors`, `before`,
`infohash`) is applied first (#652). With `redirect` on, the download proxy answers with a redirect instead.
`prefer_magnet` picks the magnet when both exist.

**Grabbing from the search page:**

1. Parse the title and match it to the library. A match is shown with its rule results.
2. **Override match** lets the user choose another movie, episodes, album or book, and the quality and language.
3. A matched release goes through the grab service as `interactive`.
4. A release matching nothing is grabbed as `media_type = none`: tracked in the queue, under the seeding rules,
   never imported, and it can be adopted into a title later (pipeline design).
5. "Grab selected" repeats this per release and reports each result.

`/indexers/settings` holds the download settings for unmatched grabs: default category, category mappings
(indexer categories to qBittorrent category), priority, initial state, sequential order, first and last pieces
first, content layout.

### 3.5 Definitions

- Jackett's files **unchanged**, taken from its repository at a recorded commit. The engine reads the whole
  format of `Models/IndexerDefinition.cs` with every filter and template function in `CardigannIndexer.cs`,
  including `replaces`, `requestDelay`, `legacylinks`, `followredirect`, `keywordsfilters`,
  `preprocessingfilters`, `allowEmptyInputs`, rows `after`/`dateheaders`/`count`, `error`, `download.before`,
  `download.infohash` and `ratio`.
- A build test fails if any definition in the embedded snapshot does not load. At run time an unknown key makes
  only that definition unsupported, with the reason shown.
- Loading order, later wins by `id`: embedded snapshot, downloaded set, `custom/` folder in the data directory.
- Update daily and on demand. Keep the previous set if the new one loads fewer definitions.
- A vanished definition keeps its indexer, with a health warning. `replaces` moves an indexer to the new id.
- Contract test per definition: a saved response and the expected releases (#663).

### 3.6 Native indexers

One Go interface (`capabilities`, `test`, `search`, `download`, settings schema) with a shared base for families
(Gazelle, UNIT3D, AvistaZ and similar). Each file names its upstream file. Every torrent indexer in Jackett's and
Prowlarr's C# folders is ported, once per site: where both have it, port the one that uses the site's API. A
native indexer hides a definition of the same site in the add dialog; a configured definition keeps working and is
offered a switch that keeps its id, history and settings.

### 3.7 Cloudflare solver

`castrarium-cfsolver`, port 8191, compose network only, with a shared secret header (#656). It serves the
built-in solving; a tagged **external FlareSolverr** proxy (host, request timeout) is used instead for indexers
with that tag, and only when a response is a challenge.

| `/v1` field | Today | Target |
|---|---|---|
| `cmd` | `request.get` | also `request.post`, `sessions.create`, `sessions.list`, `sessions.destroy` |
| Request | `url`, `maxTimeout`, `proxy`, `headers`, `certificates` | also `postData`, `cookies`, `session` |
| `solution` | `url`, `status`, `response`, `cookies`, `userAgent` | also `headers`; `url` is the **final** URL after redirects |
| Envelope | `status`, `message`, `startTimestamp`, `endTimestamp` | also `version` |

- 2 solves at once by default, configurable; others queue. One deadline covers the whole escalation chain and the
  browser is closed at it (#655); the Go client allows 10 s more.
- Only `http` and `https` to public addresses, including after redirects (#656).
- `cf_clearance` is reused only with the same proxy and user agent, cached with the session (#643, #645).
- `certificates` and `/interactive/*` are our extensions.
- **Outside applications:** off by default. When on, the app serves `/flaresolverr/{token}/v1` (the token is in
  the path because FlareSolverr clients send no key) and forwards it under the same rules.

### 3.8 Application sync

Keeps the indexer lists of outside Sonarr, Radarr, Lidarr, Readarr, Whisparr, LazyLibrarian and Mylar
installations in step. Port `Applications/`.

- Level: `disabled`, `addOnly`, `fullSync` (also updates and removes).
- Fields: `name`, `baseUrl`, `apiKey`, our URL as that application sees it (`prowlarrUrl`), `syncCategories`,
  `animeSyncCategories`, `syncAnimeStandardFormatSearch`, `syncRejectBlocklistedTorrentHashesWhileGrabbing`,
  basic-auth user and password, tags.
- Each remote entry is a Torznab indexer pointing at our `/{id}/` feed with a `feed` key made for that
  application ([api-and-urls](api-and-urls.md) 2.1), never the owner's key. It can be revoked alone. Sync profile, priority,
  seed settings and tags decide what is sent.
- Runs on every indexer or application change and every 6 hours. Failures back off and raise health checks.

### 3.9 Aggregate search (Jackett)

An indexer id in the Jackett API and search page may be `all` or a filter: `tag:x`, `lang:x`, `type:x`,
`status:healthy|failing|unknown`, `test:...`, combined with `!` (not), `+` (and), `,` (or). Port
`Utils/FilterFunc*`, with its tests.

### 3.10 Order of building

1. Engine, definitions, limits, back-off, sessions, feeds and download proxy.
2. Native indexers for private sites with an API; then other private; then public.
3. Outside-facing APIs and application sync.

## 4. Data

Target tables. Shared conventions: [data-model](data-model.md).

| Table | Columns |
|---|---|
| `indexers` | `id`, `name` (unique, case-insensitive), `implementation` (`cardigann`, `torznab`, `torrent_rss`, `torrent_potato`, `native:<key>`), `definition_id`, `enabled`, `protocol` (`torrent`), `base_url`, `api_path`, `priority`, `tags`, `sync_profile_id`, `settings` (secrets encrypted), `query_limit`, `grab_limit`, `limits_unit` (`day`, `hour`), `query_timeout`, `redirect`, `prefer_magnet`, `seed_ratio`, `seed_time`, `pack_seed_time`, `multi_languages` (languages a release named multi-language has), `vip_expires`, `added_at` |
| `sync_profile` | `id`, `name`, `enable_rss`, `enable_automatic`, `enable_interactive`, `minimum_seeders` |
| `indexer_status` | `indexer_id`, `escalation_level`, `initial_failure`, `most_recent_failure`, `disabled_till`, `cookies` (encrypted), `user_agent`, `cookies_expire`, `last_rss_guid`, `last_rss_date` |
| `indexer_history` | `indexer_id`, `event_type` (`indexerQuery`, `indexerRss`, `indexerAuth`, `indexerInfo`, `releaseGrabbed`), `success`, `query`, `categories`, `source`, `host`, `user_agent`, `title`, `results`, `elapsed_ms`, `error`, `download_id`, `data`, `created_at` |
| `indexer_definition` | `id`, `source` (`embedded`, `jackett`, `custom`), `commit`, `supported`, `unsupported_reason`, `updated_at` |
| `indexer_proxies` | `name`, `type` (`http`, `socks4`, `socks5`, `flaresolverr`), `host`, `port`, `username`, `password`, `request_timeout`, `tags` |
| `application` | `name`, `type`, `sync_level`, `settings` (encrypted), `tags`, `escalation_level`, `initial_failure`, `most_recent_failure`, `disabled_till` |
| `application_indexer` | `application_id`, `indexer_id`, `remote_id`, `last_sync_at`, `error` |

Secrets are encrypted with the instance key and never returned; a write with the mask keeps the old value (#658).
Bulk add and definition update run as rows in the `command` table.

## 5. API

Conventions: [api-and-urls](api-and-urls.md).

### Castrarium UI (`/api/v1`, admin)

| Route | State |
|---|---|
| `/indexer[/{id}]`, `PUT,DELETE /indexer/editor`, `/indexer/test`, `/testall`, `/{id}/test`, `/catalog`, `/categories`, `/bulk-add/...` | Have |
| `GET /indexer/search` (`query`, `type`, `indexerIds`, `categories`, `limit`, `offset`); `-2` means all torrent indexers | Partial |
| `POST /indexer/search/grab`, `/search/grab/bulk`, `/search/match` | Partial, Build |
| `/indexer/history`, `/indexer/stats` | Have |
| `/indexer/status`, `/indexer/{id}/info`, `/indexer/definitions/update` | Build |
| `/indexerproxy[/{id}]`, `/indexerproxy/test` | Partial |
| `/syncprofile`, `/application` (with `/schema`, `/test`, `/testall`, `/{id}/sync`, `/bulk`) | Build |
| `/indexer/interactive-login/...` | Have |

### Feeds (API key)

| URL | Meaning |
|---|---|
| `/{id}/api`, `/api/v1/indexer/{id}/newznab[/api]` | Torznab feed |
| `/{id}/download`, `/api/v1/indexer/{id}/download?link=&file=` | Fetch a release through Castrarium |

Parameters: `t` = `caps`, `search`, `tvsearch`, `movie`, `music`, `book`; `q`, `cat`, `limit`, `offset`,
`extended`, `minage`, `maxage`, `minsize`, `maxsize`, `imdbid`, `tmdbid`, `tvdbid`, `tvmazeid`, `traktid`, `rid`,
`doubanid`, `season`, `ep`, `year`, `genre`, `artist`, `album`, `label`, `track`, `author`, `title`, `publisher`.

- `caps` lists what the indexer really supports.
- Items carry `torznab:attr` for `category`, `size`, `seeders`, `peers`, `infohash`, `magneturl`,
  `downloadvolumefactor`, `uploadvolumefactor`, `minimumratio`, `minimumseedtime`, `imdbid`, `tmdbid`, `tvdbid`.
- `link` and `magneturl` are download proxy URLs; `link` is encrypted so it cannot fetch other hosts.
- Errors: `100` bad key, `200`/`201` bad parameter, `202` unknown `t`, `410` disabled, `429` backed off or limited.
- `id=0` answers caps and one test release, for connection tests.

### Prowlarr API (`/prowlarr/api/v1`, `X-Api-Key`)

Upstream paths and payloads: `indexer` (with `schema`, `test`, `testall`, `action/{name}`, `bulk`, `categories`),
`indexerstatus`, `indexerstats`, `search` (GET, POST, `bulk`), `history` (with `since`, `indexer`),
`applications`, `appprofile`, `indexerproxy`, `downloadclient` (the one qBittorrent), `notification`, `tag`,
`customfilter`, `command`, `config/*`, `health`, `log`, `system/*`. Shared resources are served by
[platform](platform.md). The feeds also answer under `/prowlarr/`.

### Jackett API (`/jackett/api/v2.0`, also `/api/v2.0`; `apikey`)

| Path | Purpose |
|---|---|
| `indexers`, `indexers/{id}/config`, `indexers/{id}/test`, `DELETE indexers/{id}`, `indexers/cache` | Manage and view cached results |
| `indexers/{id\|all\|filter}/results` | Manual search (JSON) |
| `.../results/torznab[/api]` | Torznab |
| `.../results/potato` | TorrentPotato |
| `server/config`, `server/logs`, `server/adminpassword`, `server/update` | Settings. `update` reports our version |
| `/dl/{id}` | Download proxy |
| `/bh/{id}` | Save the release into the configured blackhole folder, which may not be in a library root |
| `/img/{id}` | Poster proxy |
| `/UI/Dashboard`, `/UI/Login` | Redirect to `/indexers` and `/login` |

`/dl`, `/bh`, `/img` answer under `/jackett` and at the root. Indexer ids are the definition ids, as in Jackett.
The optional OMDb key resolves an IMDb id to a title for sites without id search. Server shutdown and restart go
through the controller.

## 6. Screens

Updated live by server-sent events.

| Page | Content and actions | Upstream URL |
|---|---|---|
| `/indexers` | Table: status, name, protocol, privacy, priority, sync profile, added, VIP expiry, categories, tags. Add, edit, test all, bulk edit, sort, filter, custom filters, info panel | `/` |
| Add and edit | Picker with protocol, privacy, language and category filters; generated settings fields | |
| `/indexers/search` | Query, type, indexers or filter expression, categories; results: age, title, indexer, size, files, grabs, peers, category, flags; grab, grab selected, override match, download | `/search` |
| `/indexers/history` | Event type, indexer, success, query, source, host, date; details; clear | `/history` |
| `/indexers/stats` | Period and indexer filters; queries, grabs, failures, response time, by user agent and host | `/indexers/stats` |
| `/indexers/proxies` | Proxies and their tags | `/settings/indexers` |
| `/indexers/applications` | Applications, sync level, sync profiles, sync now | `/settings/applications` |
| `/indexers/settings` | Unmatched grab settings, cache, blackhole folder, OMDb key, solver concurrency and outside access | `/settings/downloadclients` |

`/search` belongs to Discover's search, so the indexer search lives at `/indexers/search`
([api-and-urls](api-and-urls.md)).

## 7. Background jobs and events

Schedules are editable; defaults:

| Job | Default | Process |
|---|---|---|
| RSS sync (pipeline step 8) | per library, as in [platform](platform.md): movies 30 min, others 15 min | worker |
| Definition update; history clean-up (keep 30 days) | 24 h | worker |
| Application sync | 6 h and on change | worker |
| Health checks, VIP expiry | 6 h | worker |
| Solver session sweep | 30 s | cfsolver |

Health checks: no indexer enabled, indexers failing, failing for long, no definition, outdated definition, proxy
failing, application failing, VIP expiring or expired.

Events: `indexer.failed`, `indexer.disabled`, `indexer.recovered`, `indexer.definition_updated`; grabs use
`download.grabbed`.

## 8. Acceptance tests

1. A challenge page, then a login page: both are failures on the indexer, not empty results.
2. Six failures give the periods in 3.2; one success lowers the level; no escalation in the start-up window.
3. With `query_limit=3`, the fourth search skips the indexer and the feed answers `429`, also after a restart.
4. Ten searches on a login tracker sign in once.
5. One indexer hangs: the others' results arrive in their own time.
6. A Sonarr or Radarr Torznab parser reads `/{id}/api`, searches by id and season, and downloads through
   `/{id}/download` without seeing the passkey.
7. Every embedded Jackett file loads unchanged; a custom definition overrides one without a rebuild.
8. Every native indexer passes its saved-response test.
9. An unmatched grab creates a `none` download that is never imported and can be adopted.
10. Contract tests for the Prowlarr and Jackett APIs, with the calls real clients make.
11. Application sync adds, updates and removes entries in a fake Sonarr and Radarr as the level allows.
12. `/v1`: get, post, sessions, proxy; never exceeds `maxTimeout`; private address refused; `url` is final.
13. No API response or log line contains a key, password, cookie or passkey.

## 9. Open items

**Decisions for the user:** None.

**Verify before building:**

- FlareSolverr's source was not available. Check the `sessions.*` commands, `version` and the error status
  against it. `request.get` and `request.post` are checked against Prowlarr's client.
- The remote payloads for Whisparr, LazyLibrarian and Mylar, against Prowlarr's `Applications/` proxies.
- The request and response bodies of Jackett's management routes, against its controllers and web UI.
