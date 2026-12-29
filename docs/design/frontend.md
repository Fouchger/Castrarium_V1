# Frontend

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#702](https://github.com/Fouchger/Castrarium/issues/702)

## 1. Purpose and sources

The shell, the site map and every screen. What a screen does belongs to its area document; this one says where it is,
what is on it, who may use it and how far we are.

| Source | Used for |
|---|---|
| Sonarr `f8e9c8e6c3` `frontend/src/` | The look; Activity, Wanted, Calendar, Statistics, System, Settings, search and import dialogs |
| Seerr `262787e421` `src/` | Discover, requests, issues, users, profile |
| Radarr, Prowlarr, Lidarr, Readarr `frontend/src/` | Their library and indexer screens |
| Bazarr, autobrr, cross-seed, qbit_manage | Their features, in our shell |
| `web/src/pages`, `web/src/components` | Today |

The look is fixed by [target architecture](target-architecture.md) section 4; the colours are
[theme-purple.css](theme-purple.css). URLs from the source applications: [api-and-urls](api-and-urls.md).
Built with Next.js, React and Tailwind.

`Have` = the page exists with the main actions; `Partial` = exists, lacks listed things; `Build` = new. All existing
pages also need restyling (#739), not repeated per row. States were judged from routes and components, not by running
the application.

## 2. Shell (#737, #738)

| Part | Design | State |
|---|---|---|
| Header, 56 px, full width | Logo (to the user's home), library search, actions menu (keyboard shortcuts, restart, shut down, sign out), user menu (profile, settings), request and issue badges | Partial |
| Header search | Type-ahead over our library (series, movies, artists, authors; titles and aliases) with "Search for new …" at the end; Enter opens `/search` | Partial |
| Sidebar, 220 px | Section 3; badges for queue, pending requests, open issues, wanted, health; overlay with swipe on small screens | Partial |
| Page toolbar | Actions left; view, sort, filter, options right; overflow menu when narrow | Build |
| Content | 32 px padding, 16 px small screens | Partial |
| Theme | Auto, dark, light; header colour full or gradient; colour-impaired mode (patterns as well as colour on progress and calendar) | Partial |
| Keyboard | `?` shortcut list, `s` focus search, `Esc` close dialog, `Enter` confirm, `Ctrl/Cmd+S` save settings | Build |
| Live updates | Event stream updates tables, badges and progress; timers as fallback | Build |
| System dialogs | Connection lost, application updated (reload), restart required | Build |
| First run | `/setup`: setup token, owner sign-in, media server, root folders, VPN and qBittorrent, indexers; each step after sign-in can be skipped | Partial |
| Installable app | Manifest, service worker, Web Push (#712, #697) | Partial |
| Language | Per-user locale; every string translated (#707) | Partial |
| URL base | All links and assets honour it | Build |

Every page has: loading skeleton, empty state with the next action, error with retry, and a failed action shows why
(#709). Dialogs trap focus, close on `Esc`, warn about unsaved changes and have names for screen readers (#713).

### 2.1 Shared components

| Component | Rules | Used by | State |
|---|---|---|---|
| Table view | Sortable columns; **Options**: show, hide, reorder columns, page size; choices kept per user | All lists | Partial |
| Poster and overview views | Size and detail options | Libraries, collections, discover | Partial |
| Jump bar, virtualised list | By the sort's first letter; 10,000 items stay smooth (#710) | Libraries | Partial |
| Filters and custom filters | Built-in filters plus saved filters on any column, stored on the server per user | Libraries, activity, indexers, search dialogs | Partial |
| Select mode | Checkboxes, shift range, count, bulk actions in a bottom bar | Libraries, activity, wanted | Partial |
| Schema form | Provider cards, then fields from the server's schema, "advanced" hidden, Test, Save, clone, test all | Indexers, connections, lists, download client, metadata | Partial |
| Interactive search | Section 5.10 | Titles, wanted | Partial |
| Manual import | Section 5.10 | Queue, wanted, libraries | Partial |
| Rename preview | Old → new list, select, run | All libraries | Partial |
| File manager | Files with quality, languages, group, edition, flags, media info; edit (also in bulk), delete | All libraries | Partial |
| History dialog | Rows for one title, mark failed | All libraries | Partial |
| Delete dialog | Delete files switch, add exclusion, lists what will go and what will stay | All libraries | Partial |
| Root folder picker and folder browser | Server folders only, free space | Add, edit, settings | Partial |
| Tag input | One tag list | Everywhere tags apply | Partial |

**TVDB attribution** (required by TVDB, <https://www.thetvdb.com/api-information>, Attribution tab). One shared
block: TVDB's brand logo (the variant for the theme's background), the text "Metadata provided by TheTVDB. Please
consider adding missing information or subscribing." and a direct link to TheTVDB.com.

| Where | Rule |
|---|---|
| Every page showing series, season or episode data (library, detail, add, Library Import, calendar, wanted, activity, history, statistics, Discover and requests when the data is TVDB's) | The block, visible without opening a menu |
| System > Status, About | The block, always |
| Email with series or episode data | The text and link |
| The project README | The text and link |

It cannot be switched off.

Built for the title page, season list, request dialog, About and README (#795); the other rows apply when those pages
show TVDB data.

## 3. Site map

The sidebar. An entry shows only with its permission; a media type shows only when it has a root folder.
**Permissions**: `S` signed in, `W` Manage library, `A` Admin; others as in
[requests-and-users](requests-and-users.md) 3.6.

| Entry | Children | Route | Perm |
|---|---|---|---|
| Discover | Movies, Series | `/` | S |
| Requests | | `/requests` | S |
| Issues | | `/issues` | Manage, View or Create Issues |
| Series | Library, Add New, Library Import | `/series` | S; import W |
| Movies | Library, Add New, Library Import, Collections, From your lists | `/movies` | S; import W |
| Music | Artists, Add New, Library Import, Album studio, Unmapped files | `/music` | S; import W |
| Books | Authors, Books, Bookshelf, Add New, Library Import, Unmapped files | `/books` | S; import W |
| Calendar | | `/calendar` | S |
| Activity | Queue, History, Blocklist, Subtitle history, Subtitle blocklist | `/activity/queue` | W |
| Wanted | Missing, Cutoff unmet, Subtitles | `/wanted/missing` | S |
| Statistics | Library, Subtitles (`/system/statistics/subtitles`) | `/statistics` | S |
| Indexers | Indexers, Search, History, Stats, Proxies, Applications, Settings | `/indexers` | A |
| Downloaders | Gluetun, qBittorrent, Containers, Grabber, Seeding | `/downloaders/qbittorrent` | A |
| Users | | `/users` | Manage Users |
| Blocklist (titles) | | `/blocklist` | Manage or View Blocklist |
| Settings | Section 5.8 | `/settings` | A |
| System | Status, Tasks, Backups, Updates, Events, Log files, Plugins, Subtitle providers | `/system/status` | A |

On a phone the header keeps search and the menu button; Discover, Requests, Calendar and Activity stay one tap away.

## 4. Permissions in the interface

- A control the user may not use is hidden, not disabled. A direct URL without permission shows an "access denied"
  page. The server enforces the same rule ([api-and-urls](api-and-urls.md) 2.1).
- Library pages are read-only without `W`: no monitor toggles, search, edit or delete. File paths show only with `W`
  (#590).
- Members reach library pages to see what exists; asking for something goes through Request.

## 5. Screens

### 5.1 Discover, search and title pages (Seerr)

Rules: [requests-and-users](requests-and-users.md).

| Route | Content and actions | Perm | State |
|---|---|---|---|
| `/` | Sliders (recently added, requests, watchlist, trending, popular, upcoming, genres, studios, networks, custom); edit, reorder, reset | S; edit A | Partial |
| `/discover/movies`, `/discover/tv` | Poster grid, sort, filter panel | S | Have |
| `…/upcoming`, `…/genre/{id}`, `…/keyword`, `…/language/{code}` | Same grid | S | Build (#741) |
| `…/genres`, `…/studio/{id}`, `…/network/{id}`, `/discover/trending` | Genre cards, grids | S | Have |
| `/discover/watchlist` | Own or Plex watchlist | S | Partial |
| `/search` | Movies, series, people, artists, books; `tmdb:`, `imdb:`, `tvdb:`, `year:` | S | Partial (#700) |
| `/movie/{tmdbId}`, `/tv/{tmdbId}` | Facts, ratings, providers, trailer, dates by region, cast, crew, similar, seasons; Request, Watchlist, Blocklist, Report issue, Play on media server, Open in library, Manage slide-over | S; Manage by permission | Partial (#704, #741) |
| `…/cast`, `…/crew`, `…/recommendations`, `…/similar` | Grids | S | Have |
| `/person/{id}` | Biography, appearances, crew | S | Have |
| `/collection/{id}` | Films with status; request collection | S | Partial (#704) |
| Request dialog | Seasons or films with status, quota, advanced (profile, folder, tags, user), approve, decline, cancel, edit | Request permissions | Partial (#695, #713) |

### 5.2 Requests, issues, users

| Route | Content and actions | Perm | State |
|---|---|---|---|
| `/requests` | Rows; filters, media type, sort, user; approve, decline, edit, retry, delete | S (others' with View Requests) | Partial |
| `/issues`, `/issues/{id}` | List by status; detail with comments, resolve, reopen, delete, interactive search link | Issue permissions | Build (#689) |
| `/blocklist` | Titles hidden from discovery and requests; add, remove, filter | Blocklist permissions | Have |
| `/users` | List, sort, create, import (Plex, Jellyfin, Emby), bulk edit, delete | Manage Users | Partial (#581) |
| `/profile`, `/users/{id}` | Avatar, counts, quota, recent requests, watchlist | Own, or Manage Users | Partial |
| `…/requests`, `…/watchlist` | Full lists | Own, or View Requests / View Watchlist | Partial |
| `…/settings/{main,password,linked-accounts,permissions}` | Display name, email, locale, regions, quotas, watchlist sync; password; accounts; permission tree | Own; permissions Manage Users | Partial |
| `…/settings/notifications/{email,webpush,discord,pushbullet,pushover,telegram}` | [notifications](notifications.md) | Own, or Manage Users | Have, except Web Push: hidden and its URLs redirected until it can be delivered (#780, #697) |
| `/login`, `/login/plex/loading`, `/setup`, `/resetpassword[/{guid}]` | Local, Plex, Jellyfin, Emby, Quick Connect, OIDC | Public | Partial |

### 5.3 Libraries

**Series** (Sonarr, [series](series.md)):

| Route | Content and actions | State |
|---|---|---|
| `/series` | Index (table, posters, overview), sort, filter, footer totals; update, RSS sync; select mode: edit, rename, tags, update monitoring (season pass), delete, delete files | Partial |
| `/series/{id}` | Header; season panels; episode rows; refresh, search monitored, interactive search, rename, manage episodes, history, monitoring, edit, delete; previous and next | Partial (#706) |
| Episode dialog | Details, file and media info, history, search, subtitles | Partial |
| `/series/add` | Lookup; dialog: root folder, monitor, type, season folder, profile, tags, search missing, search cutoff unmet | Partial (#743) |
| `/series/libraryimport`, `…/{rootFolderId}` | Folder picker; per-row match and options; import | Partial |

**Movies** (Radarr, [movies](movies.md)):

| Route | Content and actions | State |
|---|---|---|
| `/movies` | Index; update all, RSS sync, manual import; select: edit, rename, tags, delete | Partial |
| `/movies/{id}` | Header with ratings, dates, collection; files, extras, cast, crew, titles; refresh, search, interactive search, rename, manage files, history, edit, delete | Partial |
| `/movies/add` | Lookup; dialog: root folder, monitor, minimum availability, profile, tags, search | Partial (#743) |
| `/movies/libraryimport`, `…/{rootFolderId}` | As series | Partial |
| `/movies/collections` | Cards with films; monitor, edit, mass edit, refresh, add a film | Partial |
| `/movies/discover` | "From your lists": list and recommended films with bulk add and exclude; also a row on `/` | Build (#744) |

**Music** (Lidarr, [music](music.md)), all Build (#749): `/music` (artist index, select mode), `/music/add`,
`/music/libraryimport`, `/music/artist/{mbid}`, `/music/album/{mbid}` (release picker, tracks), `/music/studio`,
`/music/editor`, `/music/unmapped` (inspect tags, import, delete).

**Books** (Readarr, [books](books.md)), all Build (#750): `/books` (authors), `/books/all`, `/books/shelf`,
`/books/add`, `/books/libraryimport`, `/books/author/{id}`, `/books/book/{id}` (ebook and audiobook panels: edition,
files and parts), `/books/unmapped`.

**Add New and Library Import** at `/add/new` and `/add/import` are the same screens with a tab or folder list per
media type ([api-and-urls](api-and-urls.md) 5.1).

Subtitle badges, menus, search, upload and history appear on series, movie and episode views
([subtitles](subtitles.md)).

### 5.4 Calendar and Wanted (Sonarr, all media)

| Route | Content and actions | State |
|---|---|---|
| `/calendar` | Agenda, day, week, month, forecast; go to date; media type and tag filters; episodes, film cinema, digital and physical dates, album and book releases; states: unaired, on air, downloading, downloaded, missing, unmonitored, cutoff unmet, unreleased; options: collapse multiple episodes, cover art, episode and movie information, finale, special and cutoff icons, full colour; legend; iCal link builder; RSS sync, search missing in view | Partial (#622) |
| `/wanted/missing` | Paged; tabs or filter by media type; title, episode or album, date, last searched, status; monitored filter, include specials; search selected or all (confirm), monitor or unmonitor, manual import | Partial |
| `/wanted/cutoffunmet` | As Missing, with current quality and custom format score | Partial |
| `/wanted/subtitles` | Tabs films and episodes; search one or all | Build |

### 5.5 Activity

| Route | Columns (all optional, Sonarr's set plus media type) | Actions | State |
|---|---|---|---|
| `/activity/queue` | Status, title, episode, episode title, air date, languages, quality, formats, format score, protocol, indexer, client, release title, size, output path, time left, added, progress | Refresh; grab pending; manual import; remove (one or many); adopt unmanaged; status popover with messages; filters including unknown items | Partial (#603) |
| Remove dialog | Removal method: remove from client, change category, or ignore. Blocklist: no, blocklist and search, blocklist only | | Build |
| `/activity/history` | Event, title, episode, languages, quality, formats, date, client, indexer, group, source title, score | Filter by event; details; mark failed | Partial |
| `/activity/blocklist` | Title, release title, languages, quality, formats, date, indexer | Details, remove, bulk remove, clear | Build |
| `/activity/subtitles` | Subtitle actions | Filter; blocklist | Build |
| `/activity/subtitles/blocklist` | Blocked subtitles | Remove one or all | Build |

### 5.6 Statistics (#740)

| Route | Content | State |
|---|---|---|
| `/statistics` | Filters (tags, root folder, profile); totals and charts from Sonarr: by status, type, profile, tag, root folder; episodes downloaded, missing, unaired, unmonitored; files, qualities, size on disk. The same blocks per media type (tabs) | Build |
| `/system/statistics/subtitles` | Downloads per day, by action, provider, language | Build |

### 5.7 Indexers and downloaders

| Route | Content and actions | State |
|---|---|---|
| `/indexers` | Indexer table; add, edit, clone, test all, bulk edit, info | Partial |
| `/indexers/search` | Query and results; grab, bulk grab, override match, download | Partial |
| `/indexers/history`, `/indexers/stats` | [indexers](indexers.md) | Have |
| `/indexers/proxies` | Proxies and tags | Have |
| `/indexers/applications` | Outside apps to sync to, sync level and profiles; add, test, sync now | Build |
| `/indexers/settings` | Unmatched grabs, cache, blackhole folder, OMDb key, solver concurrency and outside access | Build |
| `/downloaders/gluetun` | Settings, status, public IP, forwarded port, logs; container actions | Partial |
| `/downloaders/qbittorrent` | Connection and test, preferences, categories, completed and failed download handling, remote path mappings, logs, container actions, qBittorrent's own screens | Partial |
| `/downloaders/containers` | Every container; actions, Update All; Docker Hub sign-in | Partial |
| `/downloaders/grabber` | Dashboard: statistics, network health, recent releases | Partial |
| `…/networks` | IRC and Matrix networks, live messages, send command | Partial |
| `…/filters`, `…/filters/{id}` | Filters with tabs General, Movies and TV, Music, Books, Advanced, External, Actions, Notifications; test, import, export | Partial (#674) |
| `…/releases`, `…/lists`, `…/feeds` | Release log, action retry, clean-up, duplicate profiles; wanted-title and external lists; RSS and Torznab feeds | Build |
| `…/settings` | Proxies, API keys, program execution switch, retention | Build |
| `…/cross-seed` | Settings, folders, indexers, jobs, searchees, candidates and decisions, search now | Partial |
| `/downloaders/seeding` | Share-limit groups with preview; tasks, schedules, dry run, run log, orphans, recycle bin, config import and export | Build (#667, #673) |

Details: [grabber](grabber.md), [platform](platform.md).

### 5.8 Settings (Sonarr's layout; A)

Every page: Save and unsaved-changes guard, **Show advanced**, restart-required notice.

| Route | Content | Owner | State |
|---|---|---|---|
| `/settings` | Index of the pages | | Partial |
| `/settings/mediamanagement` | Naming per media type with token help; folders; importing; file management; permissions; root folders; external folders | [movies](movies.md), [series](series.md), [music](music.md), [books](books.md) | Partial |
| `/settings/profiles` | Quality profiles (upgrades allowed, upgrade until, format scores, minimum score and increment, grouped qualities); delay profiles (preferred protocol, torrent delay, bypass if highest quality or above score, tags); release profiles (must contain, must not contain, indexer, tags, excluded tags, air date restriction and grace); metadata profiles | [profiles](profiles.md); metadata: [music](music.md), [books](books.md) | Partial |
| `/settings/quality` | Quality definitions: title, size limits; reset | [profiles](profiles.md) | Build (#745) |
| `/settings/customformats` | Cards; conditions; clone, import, export, bulk manage | [profiles](profiles.md) | Build (#615) |
| `/settings/indexers` | Options: minimum age, maximum size, RSS sync interval, retention; the indexer list links to `/indexers` | section 3.1 of [api-and-urls](api-and-urls.md) | Build |
| `/settings/importlists` | Lists (schema form, test all), options, exclusions | [movies](movies.md) | Build (#744) |
| `/settings/connect` | Connections, triggers, tags, test all | [notifications](notifications.md) | Partial |
| `/settings/notifications/{agent}` | Request notification agents | [notifications](notifications.md) | Have |
| `/settings/metadata` | Metadata file consumers per media type | [movies](movies.md) | Build (#746) |
| `/settings/metadatasource` | Metadata sources and keys: TMDB, TVDB, MusicBrainz, Hardcover; ratings providers | [requests-and-users](requests-and-users.md) | Partial (today at `/settings/metadata`) |
| `/settings/subtitles` | Tabs Languages, Providers, Files, Search, Processing | [subtitles](subtitles.md) | Build |
| `/settings/tags` | Tags with what uses each; auto tagging | [movies](movies.md) | Build |
| `/settings/general` | Host, security, sign-in (OIDC), proxy, logging, updates, backups, development; API keys | [platform](platform.md) | Partial |
| `/settings/ui` | Calendar, dates, style, language | [platform](platform.md) | Partial |
| `/settings/requests` | Request defaults, override rules, quotas, partial requests | [requests-and-users](requests-and-users.md) | Build |
| `/settings/users` | Local and media-server sign-in, default permissions | [requests-and-users](requests-and-users.md) | Have |
| `/settings/import` | Import a Seerr installation: source, preview, options, progress, report | [requests-and-users](requests-and-users.md) | Build |
| `/settings/{plex,jellyfin,emby}` | Server, libraries, scans; Tautulli on Plex | [requests-and-users](requests-and-users.md) | Have |

Today's `/settings/{main,network,jobs,logs,about,docker,rootfolders,external-folders}` and `/downloaders/dockerhub` become
redirects, as does `/settings/downloadclients` (to `/downloaders/qbittorrent`).

### 5.9 System

Content and actions: [platform](platform.md) section 6. All A.

| Route | State |
|---|---|
| `/system/status` (health, disk space, about, more info) | Build (#740) |
| `/system/tasks` (scheduled with editable intervals, run, queue, cancel, caches) | Partial (today `/settings/jobs`) |
| `/system/backups` (back up, restore, upload, download, password) | Build (#718) |
| `/system/updates` | Build |
| `/system/events` | Partial (today `/settings/logs`) |
| `/system/logs/files`, `/system/logs/files/update` | Build |
| `/system/subtitle-providers` (state, throttle, reset) | Build |
| `/system/plugins` (external providers for indexers, lists, notifications and metadata: add by URL and secret, test, enable, remove; [music](music.md) 3.7) | Build |

### 5.10 Release search and manual import

| Dialog | Content and actions | State |
|---|---|---|
| Interactive search (from episode, season, film, album, book; Wanted) | Source, age, title, indexer, size, peers, languages, quality, format score, flags, rejections, history; sort and filter; cards on small screens; grab; grab a rejected release with confirmation; **override match** (title, episodes, quality, languages) | Partial |
| Manual import (folder or download) | Folder picker and recent folders; rows: relative path, title, season, episodes or tracks, release group, quality, languages, size, release type, formats, flags, rejections; edit per row or selection; import mode move or copy (no move out of a torrent's save path) | Partial (#622, #601) |

## 6. Acceptance tests

| # | Test |
|---|---|
| 1 | Every route in sections 3 and 5 loads directly, signed in, inside the shell; a browser test walks them |
| 2 | For each permission level, the sidebar and controls match section 3; a forbidden URL shows access denied |
| 3 | At 375 px wide no page scrolls sideways and every action is reachable |
| 4 | Both themes and colour-impaired mode pass a contrast check; status is never shown by colour alone |
| 5 | A 10,000-title library scrolls and filters without stalling (#710) |
| 6 | Keyboard only: open, search, edit, save and close each dialog |
| 7 | Stop the server: the lost-connection dialog shows; an action never fails silently (#709) |
| 8 | A queue change appears within 2 seconds without reloading |
| 9 | Each language file has every key; no hard-coded string (#707) |
| 10 | Side-by-side check against Sonarr at the pinned commit for shell, index, detail, queue, calendar and settings |

Frontend tests and lint run in CI (#711). Security headers: [platform](platform.md) (#591).

## 7. Open decisions

None.
