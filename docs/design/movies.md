# Design: movies

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#609](https://github.com/Fouchger/Castrarium/issues/609)

## 1. Purpose and source

The movie library: what films we have and want, their metadata, their files and their folders. Behaviour comes from
**Radarr** at commit `1652275184`; paths below are under its `src/` or `frontend/src/`. The look is Sonarr 5 in
purple ([frontend](frontend.md)).

Not here: parsing, matching, rules, profiles and custom formats ([decision-engine](decision-engine.md)); grab,
tracking, import of downloads, queue, history, blocklist ([download-pipeline](download-pipeline.md)); indexers
([indexers](indexers.md)); Connect ([notifications](notifications.md)); subtitle search ([subtitles](subtitles.md)).

Parts marked **shared** also apply to series; [series](series.md) links here instead of repeating them.

Rows marked `Have` were checked by reading routes, tables and the main code path, not by running the application.

## 2. Features

### 2.1 Metadata and add

| Feature (Radarr) | State | Notes | Issue |
|---|---|---|---|
| Search TMDB to add, by title, `tmdb:` or `imdb:` id | Partial | `AddMovie.tsx` uses `/api/v1/search`; no id prefixes | #743 |
| Add: root folder, monitor, minimum availability, profile, tags, search on add | Partial | API takes all; dialog lacks tags and search, defaults to the collection | #621, #743 |
| Remember last add choices | Build | | #621 |
| Folder name from the folder format, unique per movie | Partial | No uniqueness check | #617 |
| Refresh metadata, scheduled and manual | Partial | 24 h job; rules in 3.1 | |
| Status: announced, in cinemas, released, deleted | Partial | No `deleted` when TMDB drops the film | |
| Alternative titles and translations (stored), original title, user aliases | Partial | Original title only today; aliases are needed for matching | |
| Preferred metadata language, certification country | Build | | |
| Cast and crew, ratings (TMDB, IMDb, Rotten Tomatoes, Trakt, Metacritic), popularity | Partial | Stored; sources in 3.1 | |
| Recommendations | Have | Through Discover | |
| Discover from import lists, recommendations, trending and popular (`/add/discover`), bulk add and exclude | Build | A "From your lists" row in the one Discover, 3.10 | #744 |
| Editions | Partial | Parsed, stored on the file, editable, used by naming and custom formats | |
| Local copy of posters and fanart | Build | Today only the TMDB path is stored | |

### 2.2 Library views and editing

| Feature | State | Notes | Issue |
|---|---|---|---|
| Table, poster and overview views with their options | Have | `components/MovieLibrary` | #739 |
| Sort, filter | Have | Check the list in 6.1 when restyling | |
| Custom (saved) filters | Partial | Stored in the browser; Radarr stores them on the server | |
| Jump bar, virtualised lists | Partial | | #710 |
| Edit: monitored, availability, profile, path, root folder with "move files", tags | Partial | `EditMovie.tsx`; confirm path move | #743 |
| Mass edit: monitored, profile, availability, root folder (move), tags add/remove/replace | Have | `PUT /api/v1/movies/editor` | |
| Mass rename, mass delete (with files, with exclusion) | Have | | |
| Delete one movie: delete files, add exclusion | Partial | Refuses a folder holding another title or a root folder (#766); rules and confirmation in 3.6 | |
| Detail page: status, dates, path, size, files, extras, titles, history, search, previous/next | Partial | `components/LibraryMovie`; no extra files or titles tabs | |
| Compare and delete a duplicate copy found by Library Import | Partial | Must use the recycle bin | #619 |

### 2.3 Monitoring, collections, calendar, wanted

| Feature | State | Notes | Issue |
|---|---|---|---|
| Monitored flag | Have | | |
| Minimum availability | Have | | |
| Availability delay (days) | Build | Radarr `AvailabilityDelay`, default 0 | |
| Unmonitor when the file is deleted | Have | `autoUnmonitorPreviouslyDownloadedMovies` | |
| Collections: list, sort, filter, edit, mass edit, monitor films, refresh, add one film | Have | Verify filters and poster options | #704 |
| Collection monitored: new films are added | Have | `movie_collections_sync.go` | |
| Calendar: cinema, digital and physical release; agenda, day, week, month and forecast views; filters; options; legend | Partial | From stored dates, 3.11 | |
| iCal feed | Build | | #622 |
| Wanted: Missing, Cutoff Unmet; paged, sorted, filtered; search selected or all; monitor or unmonitor | Partial | 3.12 | |

### 2.4 Files, naming, import

| Feature | State | Notes | Issue |
|---|---|---|---|
| Root folders: add, remove, free space, unmapped folders | Have | `root_folder` | #616 |
| Library Import of existing folders | Partial | | #634, #773 |
| Disk scan (rescan) | Partial | `movie_disk_scan.go`; extension list differs from import | #618 |
| Stored movie file records: quality, languages, group, edition, flags, media info | Have | `movie_file` | |
| Edit and delete movie files ("Manage files") | Have | | |
| Manual import from the movie's folder | Have | | |
| Manual import from any folder, a queued download or an unmanaged download | Build | Shared with series, 3.5 | #622, #601 |
| Naming formats and tokens (3.4) | Partial | `internal/naming`; verify every token with Radarr's tests | |
| Rename files: preview and run | Have | | |
| Rename or move movie folders in bulk | Build | Radarr `RenameMovieFolderCommand` | #743 |
| Recycle bin and its clean-up, permissions, file date, hardlinks, free space, import script | Have | `internal/mediamanage` | #620 |
| Import extra files from a download (`importExtraFiles`, `extraFileExtensions`), as below | Partial | Video and subtitle types only today (#762); every listed type is to be built | #620 |
| Import existing extra and subtitle files found beside a movie, and track them | Build | | |
| Metadata files (NFO, images): Kodi, Emby, Roksbox, WDTV | Build | 3.8 | #746 |

### 2.5 Lists, tags, outside tools and not doing

| Feature | State | Notes | Issue |
|---|---|---|---|
| Import lists (every Radarr provider, CouchPotato included) and exclusions | Partial | `import_exclusion` table only; 3.7 | #744 |
| Tags, tag details (what uses a tag) | Partial | | #745, #727 |
| Auto tagging | Build | Shared; 3.9 | #745 |
| Radarr's API for outside tools, and the release name test (`/parse`) | Build | 5.2 | #703 |
| One entry per film | Partial | Castrarium's "versions" are removed; migration in 4.2 | #773 |
| Usenet, other download clients, 4K duplicate library | Not doing | Agreed limits | #654 |
| Calls to Servarr's cloud services (metadata, list and sign-in proxies, analytics) | Not doing | Replaced by TMDB, the providers' own APIs with the user's keys, and local logs | |
| Radarr's self-updater | Not doing | Replaced by ours ([platform](platform.md)) | |

Radarr's general, host and UI settings are built in [platform](platform.md).

## 3. Behaviour

### 3.1 Metadata refresh

Source: `NzbDrone.Core/Movies/RefreshMovieService.cs`, `ShouldRefreshMovie.cs`.

The scheduled run asks TMDB for the ids changed since the last run (when that run was under 14 days ago) and
refreshes those. If that gives nothing, it refreshes a movie when any of these holds:

| Condition | |
|---|---|
| Not refreshed for 180 days | |
| Status announced or in cinemas | and not refreshed in the last 12 hours |
| Released, physical date (or cinema + 90 days) within the last 30 days | and not refreshed in the last 12 hours |

A manual run refreshes everything selected.

Ratings: TMDB with the metadata; IMDb, Rotten Tomatoes and Metacritic from OMDb with the user's key; Trakt from
Trakt with the user's app key. A source with no key is left blank. Alternative titles, translations, release dates
(for the chosen certification country), collection and credits come from TMDB and are stored.

A refresh:

1. Updates every metadata field, alternative titles, translations, credits and images.
2. A film TMDB no longer has gets status `deleted`; nothing is removed.
3. Creates or updates its collection record.
4. Applies auto tags.
5. Scans the folder, per **Rescan folder after refresh** (`always`, `afterManual`, `never`); a new movie is always
   scanned.

A failed fetch changes nothing.

### 3.2 Adding

1. Fetch the film from TMDB. Reject a TMDB id already in the library.
2. Path = root folder + folder format. Reject a path that is inside or contains another title's folder, a root folder,
   or the recycle bin; if only the name collides, append ` {tmdb-<id>}` (#617). Source: `AddMovieValidator.cs`.
3. In one transaction save the movie with `add_options` (`monitor`, `searchOnAdd`, `addMethod` = manual, list,
   collection or request), tags, and remove any exclusion.
4. A worker job refreshes and scans. When the scan finishes (or is skipped): search if `searchOnAdd`; monitor the
   collection if `monitor` is `movieAndCollection`; clear `add_options`.
5. A restart between 3 and 4 resumes from the stored `add_options`. Source: `MovieScannedHandler.cs`.

There is one entry per film (`tmdb_id` is unique). Another copy of a film is an upgrade, an edition choice or a
duplicate to compare (3.5), never a second entry.

Defaults: monitor `movieOnly`, minimum availability `released`, search off.

### 3.3 Monitoring and availability

A movie is searched automatically only when **monitored** and **available**. Source: `Movie.IsAvailable`.

| Minimum availability | Available from |
|---|---|
| `announced` | at once |
| `inCinemas` | cinema date |
| `released` (also `inCinemas` with no cinema date) | the earlier of digital and physical; else cinema + 90 days; else never |

For the last two rows add the availability delay in days (it may be negative).

Status from dates: digital or physical date passed → `released`; else cinema date not
passed or unknown → `announced`; else no digital or physical date and cinema over 90 days ago → `released`; else
`inCinemas`.

Release dates are stored, so availability, calendar and Wanted never call TMDB.

A missing root folder, or an empty one, skips the scan and never marks files missing (`DiskScanService.cs`).

### 3.4 Naming (shared rules, movie tokens)

| Setting | Default (as Radarr) | Values |
|---|---|---|
| `renameMovies` | off | |
| `replaceIllegalCharacters` | on | |
| `colonReplacementFormat` | smart | delete, dash, spaceDash, spaceDashSpace, smart (series also custom) |
| `standardMovieFormat` | `{Movie Title} ({Release Year}) {Quality Full}` | |
| `movieFolderFormat` | `{Movie Title} ({Release Year})` | |

A migrated install keeps the values it had, so an upgrade renames nothing. The settings page shows live examples and
validation, as Radarr's `config/naming/examples`.

| Group | Tokens |
|---|---|
| Title | `{Movie Title}`, `{Movie CleanTitle}`, `{Movie TitleThe}`, `{Movie CleanTitleThe}`, `{Movie TitleFirstCharacter}`, `{Movie OriginalTitle}`, `{Movie CleanOriginalTitle}`; `:XX` picks a language |
| Film | `{Release Year}`, `{Movie Certification}`, `{Movie Collection}`, `{Movie CollectionThe}`, `{Movie CleanCollectionThe}`, `{ImdbId}`, `{TmdbId}`, `{Edition Tags}` |
| File | `{Original Title}`, `{Original Filename}`, `{Release Group}`, `{Quality Full}`, `{Quality Title}`, `{Quality Proper}`, `{Quality Real}`, `{Custom Formats}`, `{Custom Format:name}` |
| Media info | `{MediaInfo Simple}`, `Full`, `VideoCodec`, `VideoBitDepth`, `AudioCodec`, `AudioChannels`, `AudioLanguages`, `AudioLanguagesAll`, `SubtitleLanguages`, `SubtitleLanguagesAll`, `3D`, and the other `MediaInfo` forms in `FileNameBuilder.cs` |

Separators and case inside the braces, `{edition-…}` / `{imdb-…}` wrappers, truncation `:n` and empty-token
clean-up follow `Organizer/FileNameBuilder.cs`; port its tests.

### 3.5 Disk scan and existing files (shared)

Source: `MediaFiles/DiskScanService.cs`.

1. One video extension list for scan, Library Import, rename and import (Radarr's `MediaFileExtensions.cs`); subtitle
   files are the other allowed type ([pipeline](download-pipeline.md)) (#618).
2. Ignore: hidden folders, `@eadir`, `plex versions`, `.@__thumb`; `._*`, `.unmanic*`, `.DS_Store`, `Thumbs.db`;
   extras folders (`extras`, `featurettes`, `trailers`, `samples`, `behind the scenes`, `deleted scenes`,
   `interviews`, `scenes`, `shorts`, `other`, `extrafanart`) and `-trailer`-style suffixed files.
3. Remove records of files that are gone. This goes through `library` and emits `media.file_removed`.
4. New files run the import rules ([decision-engine](decision-engine.md), section 6) and are recorded **in place**:
   not moved, not renamed. A rejected file is left alone and shown in Manage Files with its reason.
5. A changed size re-reads media info.
6. Optionally create the empty movie folder, or delete empty folders (`createEmptyMovieFolders`,
   `deleteEmptyFolders`).

**Library Import**: pick a root folder → each unmapped folder is a row with a suggested TMDB match (title and year),
quality read from the files, and monitor, availability and profile (set per row or for all selected) → import runs as
a persisted command that survives a restart (#634) and reports each failure. It never renames or moves anything.

A folder whose film is already in the library is marked so. The user can compare the two (size, quality, media info),
manual import the file as a replacement, or delete the copy (to the recycle bin, #619).

**Manual import**: choose a folder, a queued download or an unmanaged download (`media_type = none`,
[pipeline](download-pipeline.md)). Each file shows movie, quality, languages, release group, edition, indexer flags,
custom formats and rejections, all editable; move or copy/hardlink (never a move out of a torrent's save path,
[pipeline](download-pipeline.md) invariant 1). It uses the pipeline's one import plan.

### 3.6 Rename, move, delete (shared)

| Action | Rule |
|---|---|
| Rename files | Preview old → new; never overwrite; move extras with the video; emit a rename event |
| Change path or root folder | Ask "move files?". Move in the worker; on failure restore the old path (`MoveMovieService.cs`) |
| Delete a file | Refuse if the root folder is missing or empty; the file and its recorded extras go to the recycle bin, or are deleted when no bin is set |
| Delete a title | Record removed; in-flight downloads become `ignored` (and leave the client if asked); history stays |
| Delete a title "with files" | As Radarr: the whole title folder goes, to the recycle bin when set |
| Recycle bin | `recycleBinCleanupDays` default 7; 0 keeps forever. Where it may be: [pipeline](download-pipeline.md) 5.5, protected folders |

**Extra files** (movies and series, as Radarr and Sonarr).

| Rule | Detail |
|---|---|
| Settings | Media Management, as theirs: "Import Extra Files" (off by default); when on, a text field of comma separated extensions (default `srt`, leading dots optional) with their help texts and examples |
| Which files | Beside the imported video (and below it for a folder download) with a listed extension, whose name starts with the video's name or parses to the same movie, or the same season and episodes. One `.nfo` per import |
| Types | Whatever the user lists, `.nfo` included. There is no other filter, as upstream |
| `.nfo` | Renamed to `.nfo-orig` when a metadata writer needs the name, as upstream |
| Tracking | Listed with the title's extra files, renamed and deleted with the video; a file they replace goes to the recycle bin |

A title's path must be below a root folder, and root folders and the bin may not overlap the download or other
protected folders ([pipeline](download-pipeline.md) 5.5).

The title folder is **never** deleted when it is a root folder, or equals, contains or is inside another title's
folder, or when the root folder is missing or empty. The title can then be removed without files, or its own recorded
files deleted one by one. A torrent whose data is inside the folder is removed through qBittorrent first
without its data ([pipeline](download-pipeline.md) 5.5); if the client cannot be reached, nothing is deleted.
Rename and path changes leave anything inside a torrent's save path where it is, and say so (invariant 1).

The confirmation lists what will go: folder path, every file with its size (files Castrarium does not record marked as
such), any torrent to be removed, and whether it goes to the recycle bin or is permanent.

### 3.7 Import lists (shared)

Source: `ImportLists/ImportListSyncService.cs`, `FetchAndParseImportListService.cs`.

| Field | Movie | Series |
|---|---|---|
| Name, enabled, automatic add | yes | yes |
| Monitor | none, movie only, movie and collection | Sonarr monitor modes, plus monitor new seasons |
| Profile, root folder, tags | yes | yes |
| Extra | minimum availability, search on add | series type, season folder, search on add, tag existing (`none`, `add`, `sync`) |

A tick every 5 minutes runs each list whose own minimum interval has passed; a failing list backs off. Items are
mapped to TMDB (series: TVDB). Skip items already in the library or excluded. Add the rest through 3.2.

**Clean library** (removed from every list): `disabled` (default), `logOnly`, `keepAndUnmonitor`, and for movies
`removeAndKeep`, `removeAndDelete`; for series `keepAndTag` (with a chosen tag). Never clean when any list failed to sync.
`removeAndDelete` needs a confirmation when saved. It is an automatic removal, so it deletes only the files recorded
for the title (to the recycle bin when set) and the folder only when empty ([pipeline](download-pipeline.md) 5.5).

| Provider | Movies | Series | State | Phase |
|---|---|---|---|---|
| TMDB (list, person, company, keyword, popular/discover, user or account) | yes | yes | Build | 1 |
| Trakt (user list, list, popular, smart list) | yes | yes | Build | 1 |
| Plex watchlist and Plex RSS | yes | yes | Build (share with #696) | 1 |
| Another Radarr / Sonarr | yes | yes | Build | 1 |
| RSS, custom URL list | yes | yes | Build | 1 |
| IMDb list: the list's CSV export, by URL or upload, and any public list URL that needs no private service | yes | yes | Build | 2 |
| Simkl | yes | yes | Build | 2 |
| StevenLu (standard and custom) | yes | no | Build | 2 |
| MDBList, MyAnimeList, AniList | no | yes | Build | 2 |
| CouchPotato | yes | no | Build | 3 |

A provider that needs sign-in (Trakt, Simkl, MyAnimeList, AniList, TMDB account) takes the **user's own app keys** and
signs in directly with the provider; keys and tokens are encrypted and refreshed by the worker. Settings show the
redirect address to register. Each provider's fields are those of its `*Settings.cs` file. Items that only carry IMDb,
MAL or AniList ids are mapped to TMDB or TVDB ([series](series.md) 3.8).

Exclusions: list, add, bulk remove; offered when deleting; adding by hand removes it.

### 3.8 Metadata files (shared)

Source: `Extras/Metadata/`. Each consumer is off by default. Written after import, scan, rename and artwork change;
moved and deleted with their video; a file Castrarium did not write is never overwritten without the consumer being
enabled, and is recognised (and tracked) if it matches the consumer's format.

| Consumer | Movie options | Series options |
|---|---|---|
| Kodi (XBMC) / Emby | movie NFO (`movie.nfo` or file name), NFO language, collection name, TMDB URL, images | series NFO, episode guide, URL, episode NFO and thumb, series, season, episode images |
| Emby (MediaBrowser, movies) | metadata | — |
| Plex | — | `.plexmatch`, episode mappings |
| Roksbox, WDTV | metadata, images | episode metadata; series, season, episode images |

### 3.9 Tags and auto tagging (shared)

One tag list (#727). An auto tag has a name, tags, `removeAutomatically` and conditions; it is applied on add, edit
and refresh. Conditions (each may be negated or required): genre, keyword (movies), studio (movies), network
(series), original country (series), original language, year, runtime (movies), status, series type (series),
monitored, profile, root folder, tag. Source: `AutoTagging/`.

### 3.10 From your lists (Radarr's Discover)

Source: `ImportLists/ImportListMovies/`, `ImportListMoviesController.cs`, `frontend/src/DiscoverMovie/`.

A row on [Discover](requests-and-users.md) with its own full page: films on any import list that are neither in the
library nor excluded, plus (each switchable) TMDB recommendations from the library, trending and popular. Table, poster
and overview views; sort and filter, including by list and ratings; per-film "add" with the dialog of 3.2;
multi-select **bulk add** (monitor, profile, minimum availability, root folder, search on add) and **bulk exclude**;
refresh lists. Lists with automatic add off appear here only. Needs the Manage library permission.

### 3.11 Calendar and iCal

Source: `Radarr.Api.V3/Calendar/`. One query over stored release dates between `start` and `end`, optionally with
unmonitored and by tag. A film appears once per release type inside the range. States: downloaded, downloading,
missing (available and no file), unreleased, each marked monitored or not; cutoff unmet has an icon. The iCal feed has
one all-day event per chosen release type, with title, type, overview and studio.

### 3.12 Wanted

| List | Rows | Sort keys |
|---|---|---|
| Missing | no file, year known; `monitored` true (default) or false | title, year, cinema, digital and physical date, last searched |
| Cutoff unmet | has a file below the profile cutoff; same filter | the same |

Server-side paging, saved filters (any movie column: profile, tags, availability and so on), search selected or all
(confirm with the count), monitor or unmonitor selected, manual import. There is no hourly search of everything; RSS
finds new releases ([pipeline](download-pipeline.md)).

## 4. Data

### 4.1 Tables

[data-model](data-model.md) is the full schema. The library needs:

| Table | Columns |
|---|---|
| `movie_library` | `id`, `tmdb_id` (unique), `imdb_id`, `title`, `original_title`, `sort_title`, `clean_title`, `year`, `secondary_year`, `status`, `overview`, `studio`, `certification`, `original_language`, `runtime`, `genres`, `keywords`, `website`, `youtube_trailer_id`, `popularity`, `ratings JSONB`, `in_cinemas`, `digital_release`, `physical_release` (dates), `collection_tmdb_id`, `monitored`, `minimum_availability`, `quality_profile_id`, `root_folder_id`, `folder_path` (unique, required), `add_options JSONB`, `added_at`, `metadata_refreshed_at`, `last_search_at` |
| `movie_file` | `movie_id`, `relative_path`, `size`, `date_added`, `original_path`, `scene_name`, `quality`, `proper`, `real`, `languages`, `release_group`, `edition`, `indexer_flags`, `media_info`. Whether a film has a file is read from here |
| `movie_alternative_title` | `movie_id`, `title`, `clean_title`, `language`, `source` (tmdb, user) |
| `movie_translation` | `movie_id`, `language`, `title`, `overview` |
| `movie_credit` | `movie_id`, `person_tmdb_id`, `name`, `kind` (cast, crew), `character`, `job`, `order`, `image_path` |
| `movie_collection`, `collection_movie`, `movie_tag`, `collection_tag`, `tag`, `root_folder`, `media_management` | as today |
| `extra_file` (shared) | `media_type`, `movie_id` or `series_id`, `file_id`, `relative_path`, `kind` (subtitle, metadata, image, other), `consumer`, `language`, `tags` |
| `import_list` (shared) | fields of 3.7, `implementation`, `settings JSONB` (secrets encrypted), `media_type`, `last_sync_at`, `failures`, `disabled_until` |
| `import_list_item` | `list_id`, ids, `title`, `year` |
| `import_exclusion` | `media_type`, `external_id` (TMDB or TVDB id), `title`, `year`; unique per media type and id |
| `auto_tag` | `name`, `media_type`, `remove_automatically`, `tags`, `conditions JSONB` |
| `metadata_consumer` | `implementation`, `media_type`, `enabled`, `settings JSONB` |
| `custom_filter` | `page`, `user_id`, `label`, `filters JSONB` |

A manual availability mark (`status_override`, [requests-and-users](requests-and-users.md)) is cleared by the next
file change that `library` records.

### 4.2 Migration from versions

For each film with more than one entry, keep the entry with the best file in its profile (ties: the lowest version),
merge tags and history onto it, and remove the other entries. **No file or folder is moved, renamed or deleted.** The
extra files then show as unmanaged files in Library Import, with a one-time report listing them. #773 no longer
applies, as no edit renames a folder to a version name.

## 5. API

### 5.1 Castrarium API

Under `/api/v1`; conventions are in [api-and-urls](api-and-urls.md). "Have" routes are in `internal/httpapi/server.go`.

| Route | State |
|---|---|
| `GET/POST /movies`, `GET/DELETE /movies/{id}`, `PUT/DELETE /movies/editor` | Have |
| `PUT /movies/{id}` (all editable fields, `moveFiles`) | Build; replaces `/monitor` and `/qualityprofile` |
| `GET /movies/lookup?term=`, `POST /movies/import` (bulk add) | Build |
| `GET/POST /movies/commands`: `RefreshMovie`, `RenameFiles`, `MoviesSearch`, `DeleteMovieFiles`, `RenameMovie`, `RenameMovieFolder`, `MissingMoviesSearch`, `CutoffUnmetMoviesSearch` | Partial |
| `GET /movies/rename`, `/movies/{id}/files`, `/movies/{id}/moviefiles` (GET, PUT, DELETE), `/movies/{id}/folder`, `/movies/{id}/history` | Have |
| `GET /movies/{id}/titles` (user aliases: POST, DELETE), `/{id}/credits`, `/{id}/extrafiles`, `/{id}/deletepreview` | Build |
| `GET /manualimport?folder=&downloadId=&movieId=`, `POST /manualimport` | Build; replaces `/movies/{id}/manualimport` |
| `/libraryimport/folders`, `/lookup`, `/rescan`, `/copies`, `POST /libraryimport` | Have |
| `GET /collections`, `PUT /collections`, `PUT /collections/{id}`, `/{id}/monitor` | Have |
| `GET /calendar?start=&end=&unmonitored=&tags=` | Partial |
| `GET /wanted/missing`, `/wanted/cutoffunmet` with `page`, `pageSize`, `sortKey`, `sortDirection`, `monitored`, `filters` | Partial |
| `/rootfolder`, `/tag` | Have; add `DELETE /tag/{id}`, `GET /tag/detail` |
| `/importlist` (CRUD, `schema`, `test`), `/importlist/movie`, `/exclusions` (paged, bulk) | Build |
| `/metadata`, `/autotagging` (CRUD, `schema`), `/customfilter` | Build (`/settings/metadatas` is the Seerr providers, not this) |

Library writes need the **Manage library** permission ([requests-and-users](requests-and-users.md)). Commands are rows
in the `command` table and screens update live ([platform](platform.md)).

### 5.2 Radarr's API for outside tools

Served with Radarr's paths and payloads under `/radarr/api/v3` (tools set URL base `/radarr`); paths only Radarr has
are also at `/api/v3`. Authentication is `X-Api-Key` or `apikey`. Library resources: `movie` (with `editor`, `import`,
`lookup`, `lookup/tmdb`, `lookup/imdb`, `{id}/folder`), `moviefile` (with `editor`, `bulk`), `collection`, `alttitle`,
`credit`, `extrafile`, `calendar`, `wanted/missing`, `wanted/cutoff`, `rename`, `manualimport`, `rootfolder`, `tag`,
`tag/detail`, `autotagging`, `importlist`, `importlist/movie`, `exclusions`, `metadata`, `customfilter`, `command`,
`parse`, `config/mediamanagement|naming|metadata|importlist|ui`. The payload contract is Radarr's
`Radarr.Api.V3/openapi.json` at the commit above. The feed is
`/feed/v3/calendar/Radarr.ics?pastDays=7&futureDays=28&tags=&unmonitored=&releaseTypes=&apikey=` (#622).
Other resources are in [api-and-urls](api-and-urls.md).

## 6. Screens

Shell and components: [frontend](frontend.md). Every Radarr URL works; where one collides with Seerr's or Sonarr's,
[api-and-urls](api-and-urls.md) says which wins and where the other lives (#703).

| Radarr URL | Castrarium page |
|---|---|
| `/` , `/movie/{tmdbId}` | `/movies`, `/movies/{id}` |
| `/add/new`, `/add/import`, `/add/discover` | `/movies/add`, `/movies/libraryimport`, `/movies/discover` ("From your lists") |
| `/collections` | `/movies/collections` |
| `/calendar`, `/wanted/missing`, `/wanted/cutoffunmet` | same, covering all media |
| `/settings/importlists`, `/metadata`, `/tags`, `/mediamanagement` | same |

The `/add/…` rows hold under the `/radarr` base; at the root, `/add/new` and `/add/import` show a chooser shared with series.

### 6.1 Movies index

Toolbar: update all, RSS sync, select mode, manual import; view, sort, filter, options. Sort: monitored/status,
title, original title, collection, studio, profile, added, year, cinema/digital/physical/release date, ratings,
popularity, path, size, certification, original language, tags. Filters: all, monitored, unmonitored, missing,
wanted, cutoff unmet, plus saved custom filters on any column. Footer: legend and totals. Select mode: edit, rename, set
tags, delete.

### 6.2 Movie detail

Toolbar: refresh and scan, search, interactive search, preview rename, manage files, history, edit, delete;
previous/next. Header: poster, title, certification, year, runtime, ratings, links, trailer, monitor toggle, status,
release dates, path, profile, size, collection (with monitor toggle), language, studio, genres, tags. Sections:
files, extra files, cast, crew, alternative titles.

### 6.3 Other pages

| Page | Content and actions |
|---|---|
| Add new | Search box; result cards; add dialog of 3.2 |
| Library Import, Manual import | 3.5 |
| From your lists | 3.10 |
| Collections | Cards with their films (in library, missing, excluded); add one; edit; select and set monitored, monitor films, profile, availability, root folder, search on add; refresh |
| Calendar | Agenda, day, week, month, forecast; one entry per release type; colours: downloaded, downloaded unmonitored, missing monitored, missing unmonitored, queued, unreleased, cutoff unmet; options: show cinema/digital/physical, movie information, cutoff icon, full colour; iCal link builder; RSS sync, search missing |
| Wanted | Paged tables; search selected/all (confirm), monitor/unmonitor selected, manual import |
| Settings: Media Management, Import Lists, Metadata, Tags | As Radarr; sections shared with series show both |

## 7. Jobs and events

Run by the worker; every schedule is editable, with these defaults. Scheduler and events are in
[platform](platform.md) and [pipeline](download-pipeline.md) 6.

| Job | Every | Today |
|---|---|---|
| Refresh movies (and scan) | 24 h | "Refresh Movies" and "Movie Disk Scan", merge |
| Provider token refresh | before expiry | Build |
| Refresh collections | 24 h | Have |
| Import list sync | 5 min tick | Build |
| Clean recycle bin | 24 h | Have |
| Housekeeping (orphan rows and extra-file records, unused images) | 24 h | Build |
| RSS sync, movies (`RssSyncMovies`) | 30 min; minimum 10, 0 off; editable | pipeline step 8 (#598). A feed due for two libraries at once is fetched once ([platform](platform.md)) |

Events: `media.added`, `media.file_added`, `media.file_removed`, `media.file_renamed`, `media.removed`. Each movie job
is a command whose progress the UI can read.

## 8. Acceptance tests

1. Add a collection film with defaults: one movie, collection not monitored, no search.
2. Two films with the same title and year get different folders; neither import touches the other's file (#617).
3. Stop the worker after "add" and before the scan; on restart the options are applied and search runs once.
4. A `.m2ts` and an `.iso` file survive a scan.
5. Scan with the root folder unmounted: no record removed, nothing unmonitored.
6. Availability: table of 3.3 with delay −7, 0, 7, as a unit test.
7. Every token in 3.4 matches Radarr's `FileNameBuilder` tests.
8. Library Import of 500 folders, restarted half way, ends with each folder imported once or listed with a reason,
   and no file renamed or moved.
9. Delete with files removes the whole title folder to the recycle bin after listing it; it refuses for a folder
   holding another title or a root folder, and removes a torrent inside it through qBittorrent first.
10. A list sync with one failing list removes or unmonitors nothing.
11. A calendar client subscribes to the iCal URL with only the API key and sees one event per release date.
12. Calendar and Wanted answer for 5,000 movies without calling TMDB.
13. A library with two versions of a film migrates to one entry; every file is still on disk and listed.
14. Radarr API responses for the library resources validate against its `openapi.json`; a Radarr client can list,
    add, edit, search and delete.
15. From your lists: bulk add 20 and exclude 5; neither set reappears.
16. An IMDb CSV uploaded or fetched by URL adds the listed films.
17. A title path outside every root folder, a root folder or recycle bin overlapping the download root, and a
    delete with files of such a folder are all refused; bin clean-up leaves a file it did not put there.

## 9. Open items

**Decisions for the owner:** none.

**To verify before building:**

- IMDb's CSV export: which form is available by URL today, and its columns.
- Trakt, Simkl, MyAnimeList and AniList: terms and redirect rules for an app the user registers.
- OMDb: that the user's key returns IMDb, Rotten Tomatoes and Metacritic ratings, and its daily limit.
- TMDB: how far back the changed-ids endpoint reaches.
