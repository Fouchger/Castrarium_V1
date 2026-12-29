# Design: series

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#623](https://github.com/Fouchger/Castrarium/issues/623)

## 1. Purpose and source

The series library: series, seasons, episodes and episode files. Behaviour comes from **Sonarr** at commit
`f8e9c8e`; paths below are under its `src/` or `frontend/src/`.

Read with [movies](movies.md): its **shared** sections (disk scan 3.5, rename and delete 3.6, import lists 3.7,
metadata files 3.8, tags 3.9, tables and routes for these) apply here and are not repeated. Rules, parsing and matching
are [decision-engine](decision-engine.md); grab, import, queue, history and blocklist are
[download-pipeline](download-pipeline.md).

Rows marked `Have` were checked by reading routes, tables and the main code path, not by running the application.

## 2. Features

### 2.1 Metadata and add

| Feature (Sonarr) | State | Notes | Issue |
|---|---|---|---|
| TVDB numbering, text and ids (tvdb, imdb, tmdb, tvmaze, tvrage) | Partial | TVDB and IMDb ids stored (#774). Episode matching (#786) and in-place renumbering (#797) exist but nothing calls them, so the library still uses TMDB numbering; a renumbered series already refreshes from TVDB (#802) | #629, #684, #753 step 3 |
| Absolute and scene numbers, series type standard, daily, anime | Partial | Type stored; `absolute_number` column added but not filled (#797); no scene numbers | #628, #629 |
| Scene names and numbering (TheXEM) and user aliases | Build | 3.7 | #624 |
| Refresh, scheduled and manual, including removed and renumbered episodes | Partial | Only adds and updates | #721 |
| Status continuing, ended, upcoming, deleted; network, air time, finale markers | Partial | No air time or finales | |
| Air date **and time** in UTC | Build | Date only today | |
| Cast, ratings, genres, certification, artwork | Partial | | |
| Per-series metadata language | Build | 3.1 | |
| Every Sonarr episode order (aired, DVD, absolute and the other TVDB season types) | Build | 3.1 | |
| Lookup to add, including `tvdb:`, `tmdb:`, `imdb:` | Partial | TMDB search only | #743 |
| Add: root folder, monitor, series type, season folder, profile, tags, search missing and cutoff unmet | Partial | Dialog and API take all of them, series root folders only (#768); Sonarr layout and an end-to-end test missing | #743 |

### 2.2 Library views and editing

| Feature | State | Notes | Issue |
|---|---|---|---|
| Table, poster and overview views, sort, filter, footer totals | Have | Verify against 6.1 | #739, #710 |
| Edit: monitored, monitor new seasons, season folder, profile, type, path and root folder with move, tags | Partial | Verify path move | #743 |
| Mass edit, tags, rename, delete series, delete files | Have | Delete rules in 3.9 | #631 |
| Season Pass: update monitoring for selected series | Partial | `POST /api/v1/series/monitor`; no per-season grid | #743 |
| Detail: seasons, episodes, monitor toggles, search, interactive search, history, manage files, rename per season | Partial | | #706, #637 |
| Episode popup: details, file, history, search | Partial | | |
| Title slug URLs | Build | Stored slug | #706 |
| Statistics page | Build | 3.4 | #740 |

### 2.3 Monitoring, calendar, wanted

| Feature | State | Notes | Issue |
|---|---|---|---|
| Monitored series, season and episode | Have | | |
| Monitor modes (3.2) | Partial | `monitorSpecials`, `unmonitorSpecials`, `skip` missing | #743 |
| Monitor new seasons `all`, `none` | Have | Stored; refresh must follow 3.1 | |
| Unmonitor when a file is deleted | Have | `autoUnmonitorPreviouslyDownloadedEpisodes` | |
| Search newly aired episodes found by refresh | Build | 3.3 | #598 |
| Calendar: agenda, day, week, month, forecast | Partial | Month only, no time of day, monitored only | |
| iCal feed | Build | | #622 |
| Wanted: Missing and Cutoff Unmet, paged, filtered, bulk actions | Partial | No paging, filters or bulk actions; no specials switch | |

### 2.4 Files, naming, import, tools

| Feature | State | Notes | Issue |
|---|---|---|---|
| Stored episode file record (one file, several episodes) | Build | Today `episode.file_path`, `file_quality` | #626, #632 |
| Episode file details: quality, languages, group, hash, release type, media info, edit, mass edit | Partial | Read on demand, not stored | |
| Disk scan and Library Import | Partial | A recorded file keeps its episodes on rescan (#794) | #634 |
| Manual import from any folder, download or unmanaged download | Build | | #601, #622 |
| Naming formats, multi-episode styles | Partial | `internal/naming`; `{TvdbId}` and `{ImdbId}` filled (#774); verify every token | |
| Season folders and specials folder | Have | | |
| Rename preview and run | Have | | |
| Bulk series folder rename or move | Build | | #743 |
| Episode title required before import (`always`, `bulkSeasonReleases`, `never`) | Have | | |
| Season pack upgrade (`all`, `threshold`, `any`) | Partial | Setting stored; rule is in the engine | |
| Import lists, metadata files, extras, auto tagging | see [movies](movies.md) 2.4–2.5 | | #744, #746, #745 |
| Sonarr's API (v3 and v5) for outside tools | Build | 5.2 | #703 |

### 2.5 Not doing

| Feature | Instead |
|---|---|
| Calls to Sonarr's private cloud services (SkyHook metadata, hosted scene mappings and daily-series list, list proxies) | TVDB and TMDB directly, TheXEM, user aliases, 3.1 and 3.7 |
| Sonarr's self-updater | Ours ([platform](platform.md)) |
| Usenet, other download clients, 4K duplicate library | Agreed limits (#654) |

## 3. Behaviour

### 3.1 Metadata

Sources: **TVDB** for series, seasons, episodes, numbers, text and air times, with the user's key; **TMDB** fills
missing artwork and drives Discover. The two are joined on stored ids. Without a TVDB key, adding and refreshing
series is blocked and a health warning says so.

**TVDB access** (checked 2026-12-29: <https://www.thetvdb.com/api-information>, <https://github.com/thetvdb/v4-api>,
<https://thetvdb.com/tos>). A self-hosted app needs either a licence agreed with TVDB in advance or a
subscriber-supported key, where each user has a yearly subscription ($12 when checked). The owner holds a TVDB
project key (2026-12-29). The repository is public, so the key is never committed. Settings take an API key,
stored encrypted, and an optional subscriber PIN. Release images carry no key unless TVDB agrees to it. Wherever TVDB data is shown, the screen shows TVDB's logo and "Metadata provided by
TheTVDB. Please consider adding missing information or subscribing." linking to TheTVDB.com (the sample on the
page's Attribution tab). Where it appears is set in [frontend.md](frontend.md) 2.1. API documentation and
libraries: <https://github.com/thetvdb/v4-api>; support: <https://support.thetvdb.com/>. The terms
forbid redistributing the data and excessive calls (no number is
given), so responses are cached.
Today the code carries Seerr's public TVDB key (`internal/tvdb/tvdb.go`), not the owner's.

**Language.** Each series has a metadata language, chosen at add (default from settings) and editable. Titles and
overviews are fetched in it, falling back to the original; titles in other languages are kept for matching.

**Episode order.** Each series has a season order: any order TVDB holds for it that Sonarr offers. The chosen order
supplies the season and episode numbers used by the library, naming, search and parsing; numbers for other orders are
kept in `episode_numbering`. It can be changed only while the series folder has no episode files.

**Refresh** (source: `NzbDrone.Core/Tv/RefreshSeriesService.cs`, `RefreshEpisodeService.cs`,
`ShouldRefreshSeries.cs`). Every 12 hours a series is refreshed when any of these holds (a manual run refreshes all
chosen):

- not refreshed for 30 days;
- an aired episode outside specials is still titled `TBA`;
- otherwise, not refreshed in the last 6 hours **and** (not ended, or the last episode aired within 30 days).

In one transaction per series:

1. Update series fields, translations and seasons. A new season is monitored if monitor new seasons is `all`; a new
   season 0 is never monitored.
2. Match episodes by TVDB episode id, then update in place, add and remove. An episode that has a file or an active
   download is never deleted: it is flagged for the user (#721). Nothing is removed when the fetch failed or returned
   less than a full series.
3. A new episode takes its season's monitored state; episode 0 of a season other than 1 is unmonitored.
4. If a series that had no episodes yet gains ones aired over 14 days ago (and it is not the first refresh after add),
   episodes aired over a day ago are set unmonitored. A series that already had episodes only logs a warning.
5. Several episodes on one date in one season (3 or fewer, or specials) get times staggered by the runtime.
6. An ended series whose last season has no finale marker gets `series finale` on its last episode if it aired in the
   last 14 days or has not aired.
7. Apply auto tags, then scan the folder per **Rescan folder after refresh**.

A series the source no longer has gets status `deleted`.

### 3.2 Add and monitor modes

Add works as [movies](movies.md) 3.2, with series `add_options` (`monitor`, `searchMissing`, `searchCutoffUnmet`).
The series stays unsearched until refresh and scan have finished and the options are applied; the options survive a
restart (#634). Both search flags → one series search; else the matching search. `monitor = none` also unmonitors the
series.

Dialog defaults as Sonarr: monitor `all`, type `standard`, season folder on, both searches off; the last choices are
remembered. Sonarr sets `daily` from a list on its own service; Castrarium sets it at add when TVDB's genres mark a
talk or news show, and the user can change it. Requests set the type as [requests-and-users](requests-and-users.md)
says (anime by its keyword).

Source: `Tv/EpisodeRepository.cs` (`SetMonitored`), `EpisodeMonitoredService.cs`.

| Mode | Episodes monitored; all others, specials included, are unmonitored |
|---|---|
| `all` | every episode outside season 0 |
| `future` | not yet aired, or no date |
| `missing` | with no file |
| `existing` | with a file |
| `recent` | aired in the last 90 days, unaired or undated |
| `pilot` | episode 1 of the first season; its season stays unmonitored |
| `firstSeason`, `lastSeason` | that season |
| `monitorSpecials`, `unmonitorSpecials` | changes season 0 only; the rest is untouched |
| `none` | none |
| `skip` | leave as they are |

Modes other than the specials pair never monitor season 0. The last season is monitored for `all`, and for `future`
while the series is continuing or upcoming; otherwise a season is monitored when it has a monitored episode. An import
list that supplies seasons uses `skip` and those seasons' flags.

### 3.3 Monitoring and searching

- Automatic search needs series **and** episode monitored, and the episode aired (date-profile and release-profile
  air-date rules are in the engine).
- Unmonitoring a season unmonitors its episodes; monitoring it monitors them.
- After a refresh, monitored episodes of a monitored series that are new (or newly have an absolute number) and aired
  between 14 days ago and tomorrow are searched once. Source: `EpisodeRefreshedService.cs`.
- There is no hourly search of everything; RSS finds releases, and **Search missing** is manual.

### 3.4 Statistics

**Per series and season** (source: `SeriesStats/SeriesStatisticsRepository.cs`):

| Field | Meaning |
|---|---|
| `episodeCount` | monitored and aired, or has a file |
| `episodeFileCount` | has a file |
| `totalEpisodeCount` | all |
| `sizeOnDisk` | sum of episode files, each once |
| `nextAiring`, `previousAiring` | monitored episodes only |

The progress bar is `episodeFileCount / episodeCount`. Request availability is a different calculation
([pipeline](download-pipeline.md) 6, #686).

**Statistics page** (source: `Statistics/`, `Sonarr.Api.V5/Statistics/`; screen in [frontend](frontend.md) 5.6):

| Block | Values |
|---|---|
| Series | total, monitored, unmonitored, completed, continuing, ended, upcoming, deleted; standard, daily, anime |
| Seasons and episodes | seasons, completed seasons; total, monitored, downloaded, missing, unaired episodes |
| Media | episode files, size on disk |
| By quality profile | series, files, size |
| By quality | files, size |
| By tag | series, files, size |

Filters, each with "not": root folder, tag, quality profile, series type; plus monitored.

### 3.5 Naming

| Setting | Default (as Sonarr) |
|---|---|
| `renameEpisodes` | off |
| `replaceIllegalCharacters` | on |
| `colonReplacementFormat` (and `customColonReplacementFormat`) | smart |
| `multiEpisodeStyle` (`extend`, `duplicate`, `repeat`, `scene`, `range`, `prefixedRange`) | `prefixedRange` |
| `standardEpisodeFormat`, `animeEpisodeFormat` | `{Series Title} - S{season:00}E{episode:00} - {Episode Title} {Quality Full}` |
| `dailyEpisodeFormat` | `{Series Title} - {Air-Date} - {Episode Title} {Quality Full}` |
| `seriesFolderFormat` | `{Series Title}` |
| `seasonFolderFormat`, `specialsFolderFormat` | `Season {season}`, `Specials` |

A migrated install keeps its values, so an upgrade renames nothing.

| Group | Tokens |
|---|---|
| Series | `{Series Title}`, `{Series CleanTitle}`, with `Year`, `WithoutYear`, `The`, `TheYear`, `TheWithoutYear` forms, `{Series TitleFirstCharacter}`, `{Series Year}` |
| Numbers | `{season:00}`, `{episode:00}`, `{absolute:000}`, `{Air-Date}`, `{Season Title}`, `{Season CleanTitle}` |
| Episode | `{Episode Title}`, `{Episode CleanTitle}` |
| Ids | `{ImdbId}`, `{TvdbId}`, `{TmdbId}`, `{TvMazeId}` |
| File | `{Release Hash}` plus the file and media info tokens of [movies](movies.md) 3.4 |

Follow `Organizer/FileNameBuilder.cs`, including title truncation to the path limit; port its tests. An episode titled
`TBA` blocks rename and import as the title-required setting says.

### 3.6 Scan, Library Import and manual import

- Scan is [movies](movies.md) 3.5. A file is parsed against the series and linked to **all** episodes it holds; a
  daily series matches by air date, anime by absolute number. An unmatched file stays and shows in Manage Episodes.
- Library Import: each unmapped folder gets a suggested series; per row or for all selected: monitor, profile, series
  type, season folder, metadata language, season order. Rows show `already in library` and `duplicate match`. It is a
  persisted command.
- Manual import: choose a folder, a download or an unmanaged download; each file shows series, season, episodes,
  release group, quality, languages, release type, indexer flags, custom formats and rejections; all are editable;
  import moves or copies (hardlinks) through the pipeline's one import plan, never moving out of a torrent's save
  path (invariant 1).

### 3.7 Scene names and numbering

Source: `DataAugmentation/{Scene,Xem}/`. Replaces the hosted mappings.

- A scene mapping is an alias with an optional season offset. Sources: TVDB aliases, TheXEM names, and **user
  aliases** (add, edit, remove on the series page), which win.
- Where TheXEM maps a series, store `scene_season`, `scene_episode` and `scene_absolute` per episode, including the
  `XemService.cs` rules that extrapolate unmapped episodes and mark them unverified. Search and parsing use scene
  numbers; files are named with library numbers.
- TheXEM is fetched by the **Update scene mapping** task. If it cannot be reached, stored mappings stay.

### 3.8 Items from import lists

A list item is mapped to TVDB by its TVDB id, else IMDb or TMDB id, else exact title and year. MyAnimeList and AniList
ids are mapped through a public id mapping. An item that cannot be mapped is listed with the reason, never guessed.

### 3.9 Delete

The rules of [movies](movies.md) 3.6 apply, with the series folder as the title folder: **with files**, the whole folder
goes (to the recycle bin when set), but never when it is a root folder or holds another title, and the confirmation
lists what will go. Deleting single files: one shared by several episodes goes only with all of them selected, and the
dialog names them. In-flight downloads are set `ignored`; history stays (#633).

## 4. Data

[data-model](data-model.md) is the full schema. The series library needs:

| Table | Add or change |
|---|---|
| `series_library` | `tvdb_id`, `tmdb_id`, `tvmaze_id`, `tvrage_id` (Sonarr API field), `imdb_id`, `title_slug` (unique), `sort_title`, `clean_title`, `air_time`, `first_aired`, `last_aired`, `season_order`, `metadata_language`, `ratings JSONB`, `add_options JSONB`; `root_folder_id`; `folder_path` unique and required |
| `season` | `title`, `poster_path` |
| `episode` | `tvdb_id`, `absolute_number`, `scene_season`, `scene_episode`, `scene_absolute`, `unverified_scene_numbering`, `air_date_utc`, `finale_type`, `last_search_at`, `episode_file_id`; drop `file_path`, `file_quality`, `file_size`; `has_file` derived from `episode_file_id` |
| `episode_file` (new) | `series_id`, `season_number`, `relative_path` (unique per series), `size`, `date_added`, `quality`, `proper`, `real`, `languages`, `release_group`, `release_hash`, `scene_name`, `release_type`, `indexer_flags`, `media_info` |
| `episode_numbering` (new) | `episode_id`, `season_order`, `season_number`, `episode_number` |
| `series_alternative_title` (new) | `series_id`, `title`, `clean_title`, `season_number`, `scene_season_number`, `source` (tvdb, xem, user) |

Migration: build `episode_file` by grouping today's `file_path` per series, then drop the old columns. The TVDB remap
is pipeline step 3 and updates rows in place.

## 5. API

### 5.1 Castrarium API

Under `/api/v1`; see [api-and-urls](api-and-urls.md). Shared routes are in [movies](movies.md) 5.

| Route | State |
|---|---|
| `GET/POST /series`, `GET/DELETE /series/{id}`, `PUT/DELETE /series/editor` | Have |
| `PUT /series/{id}` (all editable fields, seasons, `moveFiles`) | Build |
| `GET /series/lookup?term=`, `POST /series/import` (bulk add) | Build |
| `POST /series/monitor` (Season Pass: monitored, seasons, mode) | Partial |
| `GET /series/{id}/episodes`, `PUT /series/episodes/monitor`, `PUT /series/{id}/season/{n}/monitor` | Have |
| `GET /series/{id}/episodefiles`, `PUT /series/{id}/episodefiles` (mass edit) | Build; `DELETE` is Have |
| `GET/POST /series/{id}/aliases`, `PUT/DELETE /series/{id}/aliases/{aliasId}`, `GET /series/{id}/deletepreview` | Build |
| `GET /series/rename`, `POST /series/{id}/rename`, `/series/episodes/{id}/rename` | Have |
| `GET/POST /series/commands`: `RefreshSeries`, `SeriesSearch`, `DeleteSeriesFiles`; add `SeasonSearch`, `EpisodeSearch`, `MissingEpisodeSearch`, `CutoffUnmetSearch`, `RenameSeries`, `MoveSeries` | Partial |
| `GET /series/{id}/releases`, `POST /series/episodes/{id}/grab`, `/search`, `GET /series/{id}/history` | Have |
| `/libraryimport/series/*` | Have |
| `GET /calendar` (as movies; adds `premieresOnly`, `includeSpecials`) | Partial |
| `GET /wanted/episodes/missing`, `/wanted/episodes/cutoffunmet` with paging, `monitored`, `includeSpecials`, filters by series, profile, type, tags | Partial |
| `GET /statistics` (filters of 3.4) | Build |

Library writes need the **Manage library** permission.

### 5.2 Sonarr's API for outside tools

Served with Sonarr's paths and payloads under `/sonarr/api/v3` and `/sonarr/api/v5`; unambiguous paths also at the root
([api-and-urls](api-and-urls.md)). Authentication is `X-Api-Key`, `apikey` or bearer. Library resources: `series` (with
`editor`, `lookup`, `import`, `{id}/folder`), `seasonpass`, `episode`, `episode/monitor`, `episodefile` (with bulk),
`calendar`, `wanted/missing`, `wanted/cutoff`, `rename`, `manualimport`, `parse`, `rootfolder`, `tag`, `tag/detail`,
`autotagging`, `customfilter`, `importlist`, `importlistexclusion`, `metadata`, `command`, `statistics` (v5),
`languageprofile` (v3, one fixed profile). The payload contract is each version's `openapi.json` at the commit above.
Feeds: `/feed/v3/calendar/Sonarr.ics` and `/feed/v5/calendar/Sonarr.ics`
(`pastDays=7&futureDays=28&tags=&unmonitored=&premieresOnly=&asAllDay=&apikey=`) (#622).

## 6. Screens

| Sonarr URL | Castrarium page |
|---|---|
| `/series`, `/series/{titleSlug}` | `/series`, `/series/{id}` (digits are our id, anything else a stored slug; `/sonarr/series/{slug}` always reads a slug) (#706) |
| `/add/new`, `/add/import`, `/add/import/{rootFolderId}` | `/series/add`, `/series/libraryimport`, `/series/libraryimport/{id}` |
| `/serieseditor`, `/seasonpass` | `/series` in select mode |
| `/calendar`, `/wanted/missing`, `/wanted/cutoffunmet` | same, covering all media |
| `/statistics` | `/statistics` |

The `/add/…` rows hold under the `/sonarr` base; at the root, `/add/new` and `/add/import` show a chooser shared with movies.

Where these meet Radarr's and Seerr's URLs, [api-and-urls](api-and-urls.md) decides (#703).

### 6.1 Series index

Toolbar: update all / selected / filtered, RSS sync, select mode; view, sort, filter, options. Sort: monitored/status,
title, network, original country and language, profile, next and previous airing, added, seasons, episodes, episode
count, latest season, path, size, average size per episode, tags, rating. Filters: all, monitored, unmonitored,
continuing, ended, missing, plus saved custom filters. Select mode: edit, rename, tags, update monitoring, delete,
delete files. Footer: legend and totals.

### 6.2 Series detail

Toolbar: refresh and scan, search monitored, preview rename, manage episodes, history, episode monitoring, edit,
delete; previous and next; expand or collapse all. Header: poster, title, alternative titles, runtime, rating, network,
path, size, profile, monitored, status, language, tags, links, overview. One panel per season (specials last): monitor
toggle, `files / episodes` label, size, and search, interactive search, rename, manage files, history. Episode row:
monitor toggle, number (absolute and scene for anime, with an unverified mark), title, air date and time, runtime, size,
quality or queue state, search and interactive search; shift-click selects a range.

### 6.3 Other pages

| Page | Content and actions |
|---|---|
| Add new | Search, result cards, add dialog |
| Library Import, Manual import | 3.6 |
| Calendar | Agenda, day, week, month, forecast; options: collapse multiple episodes, cover art, episode information, finale, special and cutoff icons, full colour, first day, week header, time format, colour-impaired; states: unaired, on air, downloading, downloaded, missing, unmonitored; filters; iCal link builder; search missing in view; RSS sync |
| Wanted | Paged table: series, episode, title, air date, last searched, status; search selected or all with confirmation, monitor or unmonitor, manual import |

Screens update live ([platform](platform.md)).

## 7. Jobs and events

Every schedule is editable, with these defaults.

| Job | Every | Today |
|---|---|---|
| Refresh series (and scan) | 12 h | "Series Refresh" |
| Update scene mapping | 3 h | Build |
| RSS sync, series (`RssSyncSeries`) | 15 min; minimum 10, 0 off; editable | Build, pipeline step 8 (#598) |
| Import list sync, provider token refresh, recycle bin, housekeeping | see [movies](movies.md) 7 | |

RSS sync is per library; a feed due for two libraries at once is fetched once ([platform](platform.md)).
Events as movies,
with episode ids in the payload.

## 8. Acceptance tests

1. Add with each monitor mode to a fixture series (two seasons and specials, part aired, part on disk): the monitored
   set matches the table in 3.2.
2. Stop the worker after add, before the scan: nothing is searched; on restart the options are applied once.
3. Add with only TV root folders offered; with `/data/movies` and `/data/series` set, the default is the series one.
4. Refresh where the source drops an episode: without a file it goes; with a file it stays and is flagged; a failed
   season fetch removes nothing (#721).
5. `S01E01E02.mkv` gives one `episode_file` linked to two episodes; size counted once; deleting needs both.
6. The TVDB remap keeps every file, history row and monitored flag, and lists what it could not map.
7. Daily and anime fixtures scan to the right episodes by date and absolute number; a TheXEM fixture searches by scene
   number and names by library number.
8. Naming tests ported from Sonarr's `FileNameBuilder` tests pass, including all six multi-episode styles.
9. Calendar range query includes an episode at 23:00 UTC on the right local day; the iCal feed works with only the API
   key and honours each parameter.
10. Wanted pages 2,000 missing episodes and hides specials when asked.
11. A series on DVD order names and parses by DVD numbers; changing the order with files present is refused.
12. Delete with files removes the series folder to the recycle bin; it refuses when the folder holds another title.
13. Sonarr v3 and v5 library responses validate against `openapi.json`; a Sonarr client can list, add, edit, search and
    delete.
14. Statistics totals match a fixture library under each filter.

15. Every page and email in the [attribution table](frontend.md#21-shared-components) shows the TVDB text and a
    working link to TheTVDB.com, in both a wide and a phone-width window.

## 9. Open items

**Decisions for the owner:** none.

**To verify before building:**

- TVDB API: which access route and at what price (ask TVDB), whether its terms allow our compatible APIs to
  return the data to the owner's tools, the season types returned and the genre names for talk and
  news shows.
- TheXEM: terms of use and that its API is still served.
- Which public id mapping covers MyAnimeList and AniList to TVDB, and its licence.
