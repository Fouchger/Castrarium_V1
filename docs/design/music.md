# Design: music

Status: **proposed** · Issue: [#749](https://github.com/Fouchger/Castrarium/issues/749) ·
Based on: [target architecture](target-architecture.md), [download pipeline](download-pipeline.md),
[decision engine](decision-engine.md), [platform](platform.md)

## 1. Purpose, source and status

A library of artists, albums and tracks that is requested, searched for, downloaded, tagged and filed.

Source: **Lidarr** `f602526932`. Metadata: **MusicBrainz**, **Cover Art Archive**, **fanart.tv** and **Wikipedia**,
in place of Lidarr's own metadata service (`NzbDrone.Core/MetadataSource/SkyHook`). Nothing is built.

Start: after the [team plan](../team/README.md) gate, stage 6, on the finished pipeline.

## 2. Features

Read from `src/NzbDrone.Core`, `src/Lidarr.Api.V1` and `frontend/src`. `Build` unless said.

| Area | Feature | Status |
|---|---|---|
| Library | Artists, albums, releases (editions), media, tracks, track files | Build |
| Library | Add artist or album; monitor All, Future, Missing, Existing, Latest, First, None; new items All, New, None; search on add | Build |
| Library | Metadata profiles (primary types, secondary types, release statuses) | Build |
| Library | Choose a release per album; "any release is OK" | Build |
| Library | Poster, banner, overview and table views; filters; custom filters; mass editor; album studio; move artist; delete with files and import exclusion | Build |
| Library | Refresh from metadata; rescan folders; watch folders for changes | Build |
| Files | Disk scan, unmapped files, library import by root folder, manual import | Build |
| Files | Identify by tags and AcoustID fingerprint | Build |
| Files | Rename preview; retag preview; write tags (no, new files, all, sync); scrub tags; embed cover art | Build |
| Files | Naming: artist folder, standard and multi-disc formats and tokens; colon and illegal characters | Build |
| Files | Extra files and lyrics (`.lrc`, `.txt`) | Build |
| Files | Recycle bin, hardlinks, minimum free space, permissions, import script | Build (shared pipeline; script in section 3.6) |
| Metadata files | Kodi (XBMC), Roksbox, WDTV | Build |
| Acquire | Interactive search, automatic search, RSS, `release/push`, queue, history, blocklist, failed downloads | Build (shared pipeline) |
| Acquire | Quality profiles and definitions, custom formats, release profiles, delay profiles, indexer flags | Build on the shared engine |
| Acquire | Discography releases; remote path mappings | Build |
| Acquire | Usenet and other download clients | Not doing |
| Lists | Spotify (followed artists, saved albums, playlist), Last.fm (user, tag), MusicBrainz series, Lidarr instance, custom, Headphones import; exclusions | Build, with the user's own Spotify and Last.fm keys |
| Lists | Lidarr Lists service | Not doing: a private Lidarr service; custom and MusicBrainz series lists cover it |
| Organise | Tags, auto tagging, root folder defaults | Build |
| Views | Calendar and iCal feed, Wanted (missing, cutoff unmet), statistics | Build |
| Connect | Grab, import, upgrade, rename, retag, artist and album add and delete, health; all targets, including Subsonic | Build ([notifications](notifications.md)) |
| Requests | Request an artist or album from Discover, with approval and quotas | Build (not in Lidarr) |
| Migration | From an existing Lidarr | Build |
| API | Lidarr API for outside tools | Build |
| System | Settings, tasks, backups, logs, UI settings | [Platform](platform.md) |
| System | Plugins | Build as external providers (section 3.7) |
| System | Self-update | Not doing: Castrarium's updater replaces it |

Playback stays outside.

## 3. Behaviour

### 3.1 Pipeline rules that apply

From [download-pipeline](download-pipeline.md): `download.media_type = music` with `artist_id` and
`download_album` (an in-flight download blocks the albums it covers); the audio import allow-list is `.flac .mp3
.m4a .m4p .ogg .oga .opus .wma .wav .wv .ape .aif .aiff .aifc .mp2`, plus lyrics, images and `.cue` as extras; and
tags are never written into a file a torrent is seeding. When tag writing is on, import **copies**; re-tagging a
hardlinked file writes a new copy and replaces the library link.

### 3.2 Metadata (`metadata/music`)

| Need | Source |
|---|---|
| Search, artists, release groups (albums), releases, media, recordings, aliases, members, links, genres, ratings | MusicBrainz `ws/2` |
| Album covers | Cover Art Archive, by release group, then by release |
| Artist poster, banner, fanart, logo | fanart.tv, with the owner's key; without one, the latest album cover |
| Biography | Wikipedia summary, found through the artist's MusicBrainz link (Wikipedia or Wikidata), in the chosen language, falling back to English; stored with its source link |

- Ids are MusicBrainz ids (MBIDs). Merged ids are kept in `old_mbids` and matched.
- One limiter shared by app and worker (Redis): **1 MusicBrainz request a second**, with a User-Agent naming the
  application and a project URL, never a user's address. Back off on `503`. A mirror URL is a setting.
- Responses are cached. A large artist takes many requests, so adding is a command with progress, and interactive
  searches go ahead of refreshes.
- Refresh filters by metadata profile. An album with files is never removed; one that disappears upstream is
  flagged.
- Various Artists (`89ad4ac3-39f7-470e-963a-56509c546377`) cannot be added as an artist
  (`Identification/CandidateService.cs`).

### 3.3 States

Album status is calculated, never stored:

| Status | When |
|---|---|
| unmonitored | album or artist not monitored, and no files |
| unreleased | release date in the future |
| missing | monitored, released, no files |
| partial | some tracks of the chosen release have files |
| cutoff unmet | complete, below the profile cutoff |
| complete | every track has a file at or above the cutoff |

A download adds `downloading`, `import_blocked` and the other pipeline states on top. An album not in our library
but present on the media server counts as available for requests.

### 3.4 Release parsing, matching and rules

- Port `Parser/Parser.cs` and `QualityParser.cs` into `internal/core/release` (`ParseMusic`), tests first
  (decision engine, section 4).
- Match artist clean name and aliases, then album title; year separates same-titled albums. Ambiguity rejects.
- Rules: the shared ones plus, from `DecisionEngine/Specifications`: discography, same tracks, early release, year
  match, album requested, single album search, monitored album, deleted track file.
- Ordering is Castrarium's (decision engine, section 7), with album year match and discography or album count
  where `DownloadDecisionComparer.cs` has them.
- Indexer categories: 3000 and its sub-categories ([indexers](indexers.md)).

**Qualities** (`Qualities/Quality.cs`, groups from lowest): Trash lossy (MP3 8 to 80), Poor lossy (MP3 96 to 160,
Vorbis Q5), Low lossy (MP3 192 and 224, Vorbis Q6, AAC 192, WMA), Mid lossy (MP3 256 and V2, Vorbis Q7 and Q8,
AAC 256), High lossy (MP3 320 and V0, AAC 320 and VBR, Vorbis Q9 and Q10), Lossless (FLAC, ALAC, APE, WavPack,
24-bit FLAC and ALAC), WAV. Size limits are kbit/s, from the same file.

### 3.5 Identifying files

Port `MediaFiles/TrackImport` with its identification test cases.

1. Group files into albums by folder and tags (`TrackGroupingService`).
2. Candidates: ids in tags, then the grabbed or chosen album, then artist and title search.
3. Score each candidate release with weighted penalties (`Distance.cs`): recording id 10, album id 5, artist,
   album and track title 3, track artist, track length and tracks 2, media count and format, year and track index
   1, unmatched tracks 0.9, missing tracks 0.6, country, label, catalogue number and disambiguation 0.5.
4. Assign files to tracks with the Hungarian method (`Munkres.cs`).
5. If the album distance is over 0.15, any track over 0.40, or files or tracks are left over, fingerprint with
   AcoustID (`fpcalc` in the worker image) and score again. The default is **new files only**; never and all files
   are settings. An application key is required.
6. Accept automatically only at album distance 0.20 and track distance 0.40 or better
   (`CloseAlbumMatchSpecification.cs`, `CloseTrackMatchSpecification.cs`). Otherwise `import_blocked` with the
   reasons, resolved by manual import.

Upgrades compare per track. A replacement never leaves an album with fewer tracks than before
(`MoreTracksSpecification`, invariant 3).

### 3.6 Import script

A setting with a script path, administrators only (`MediaFiles/ScriptImportDecider.cs`). It is called with source
and destination, and `Lidarr_*` environment variables (artist, album, track file, download and media information)
under Lidarr's names. Exit code 0: the script moved the file; 2: moved and changed, rename again; 3: import
normally; anything else: import fails. The pipeline invariants still hold: the script never receives a source
inside a seeding torrent except when the mode is copy.

### 3.7 Plugins

Lidarr loads .NET plugins which add indexers, import lists, notifications and metadata consumers. Here a plugin is
an **external provider**: a service the user runs, registered by URL and secret under System > Plugins.

| Call | Answers |
|---|---|
| `GET /manifest` | name, version, contract version, the kinds offered, settings fields for each |
| `POST /indexer/search`, `/indexer/fetch` | releases; a torrent or magnet |
| `POST /importlist/items` | MusicBrainz ids |
| `POST /notification/send` | result |
| `POST /metadata/files` | files to write (name, bytes) |

Each kind appears in its normal settings page with the manifest's fields. The worker writes every file; a provider
gets no access to the library or database. Failures use the normal provider back-off. Castrarium does not install
or run plugin code itself.

## 4. Data

| Table | Columns |
|---|---|
| `artist` | `id`, `mbid` unique, `old_mbids`, `name`, `sort_name`, `clean_name`, `disambiguation`, `type`, `status` (`continuing`, `ended`, `deleted`), `overview`, `overview_source`, `genres`, `links JSONB`, `images JSONB`, `ratings JSONB`, `aliases`, `members JSONB`, `monitored`, `monitor_new_items`, `quality_profile_id`, `metadata_profile_id`, `root_folder_id`, `path`, `added_at`, `last_info_sync`, `last_search_at` |
| `album` | `id`, `artist_id`, `mbid` (release group) unique, `old_mbids`, `title`, `clean_title`, `disambiguation`, `album_type`, `secondary_types`, `release_date`, `overview`, `genres`, `links`, `images`, `ratings`, `monitored`, `any_release_ok`, `added_at`, `last_info_sync`, `last_search_at` |
| `album_release` | `id`, `album_id`, `mbid` unique, `title`, `status`, `duration_ms`, `labels`, `countries`, `release_date`, `media JSONB` (`number`, `name`, `format`), `track_count`, `monitored` (exactly one per album) |
| `track` | `id`, `album_release_id`, `artist_id` (credit), `mbid`, `recording_mbid`, `medium_number`, `track_number`, `absolute_number`, `title`, `duration_ms`, `explicit`, `track_file_id NULL` |
| `track_file` | `id`, `album_id`, `relative_path` (under the artist path), `size`, `modified_at`, `date_added`, `quality`, `revision`, `release_group`, `scene_name`, `original_path`, `indexer_flags`, `media_info JSONB`, `acoustid`, `tags_written_at` |
| `unmapped_file` | `id`, `media_type`, `root_folder_id`, `path`, `size`, `file_tags JSONB`, `reason` |
| `metadata_profile` | `id`, `name`, `primary_types`, `secondary_types`, `release_statuses` |
| `download_album` | `download_id`, `album_id` |
| `plugin` | `id`, `name`, `url`, `secret` (encrypted), `manifest JSONB`, `enabled`, `last_error` |

Types: primary Album, EP, Single, Broadcast, Other; secondary Studio, Compilation, Soundtrack, Spokenword,
Interview, Live, Remix, DJ-mix, Mixtape/Street, Demo, Audio drama; statuses Official, Promotion, Bootleg,
Pseudo-Release.

Shared tables gain music values ([data-model](data-model.md)): `root_folder` (`media_type = music`, with default
profiles, monitor options and tags), quality profiles and definitions, release, delay and custom format profiles,
tags, history, blocklist, pending releases, remote path mappings, import lists and exclusions, requests and quotas.

Settings (`music_settings`): the `Organizer/NamingConfig.cs` fields, `write_tags`, `scrub_tags`,
`embed_cover_art`, `fingerprinting` (`never`, `new` default, `all`), `acoustid_key`, `fanart_key`,
`rescan_after_refresh`, `watch_folders`, `file_date` (`none`, `albumReleaseDate`),
`auto_unmonitor_downloaded_tracks`, `create_empty_artist_folders`, `delete_empty_folders`, `extra_extensions`,
`import_script`, `expand_by_type`.

Default names: folder `{Artist Name}`; track
`{Album Title} ({Release Year})/{Artist Name} - {Album Title} - {track:00} - {Track Title}`; multi-disc adds
`{Medium Format} {medium:00}/`.

## 5. API

### 5.1 Castrarium

Under `/api/v1/music` ([api-and-urls](api-and-urls.md)).

| Route | Does |
|---|---|
| `/artists`, `/artists/{mbid}` GET, POST, PUT, DELETE (`deleteFiles`, `addImportExclusion`) | Artists |
| `PUT, DELETE /artists/editor` | Mass edit |
| `/albums`, `/albums/{mbid}`; `PUT /albums/monitor`; `POST /album-studio` | Albums |
| `GET /search?term=`, `/artists/lookup`, `/albums/lookup` | Metadata lookup |
| `/tracks`, `/trackfiles` (GET, PUT bulk, DELETE bulk) | Tracks and files |
| `GET /rename`, `GET /retag`; `POST /commands` (`refresh`, `rescan`, `rename`, `retag`, `search`, `searchMissing`) | Actions |
| `GET, POST /manualimport`; `GET /unmapped` | Import |
| `GET /releases?albumId=\|artistId=`, `POST /releases` | Interactive search and grab |
| `/metadataprofiles`, `/naming` (with `/examples`), `/settings` | Settings |
| `/wanted/missing`, `/wanted/cutoff`, `/calendar`, `/statistics` | Lists |
| `/api/v1/plugin` (GET, POST, PUT, DELETE), `POST /api/v1/plugin/test` | Plugin providers |
| `POST /migrate/lidarr` | Section 8 |

Queue, history, blocklist, `release/push`, tags, profiles, import lists and requests are the shared routes.

### 5.2 Lidarr compatibility

Lidarr's `api/v1` with the same paths, payloads, numeric ids, `foreignArtistId` and `foreignAlbumId` (MBIDs) and
`X-Api-Key`, under `/lidarr/api/v1`, and at the root where the path is unambiguous (`/api/v1/artist`,
`/api/v1/album`). Every controller in `src/Lidarr.Api.V1` is served, including `release/push`, `command` with
Lidarr's command names, and `/feed/v1/calendar/Lidarr.ics`. `system/shutdown`, `system/restart` and `update`
answer as the platform does.

## 6. Screens

Sonarr shell ([frontend](frontend.md)), content from Lidarr, updated live. Sidebar **Music**: Library, Add New,
Library Import, Unmapped Files.

| Route | Screen and actions |
|---|---|
| `/music` | Artist index: views, sort, filter, select mode; update, rescan, RSS, search, search missing |
| `/music/add` | Search artist or album; add modal (root folder, profiles, monitor, new items, tags, search) |
| `/music/artist/{mbid}` | Header, biography, albums by type; monitor toggles; search, interactive search, rename, retag, manage files, history, edit, delete |
| `/music/album/{mbid}` | Release picker, tracks per medium with file and quality; search, interactive search, manual import, history |
| `/music/studio`, `/music/editor` | Monitoring per album across artists; mass edit |
| `/music/libraryimport` | Choose a folder, match artists to it, import in bulk |
| `/music/unmapped` | Inspect tags, manual import, delete |
| `/system/plugins` | Add, test, enable, remove providers |
| Shared: Discover, Requests, Calendar, Activity, Wanted, System, Statistics | Music rows with a media-type filter; request buttons on artists and albums |
| Settings | Media management (naming, tags, import script), Profiles (metadata profiles), Quality, Metadata, Import lists, Music sources (fanart.tv and AcoustID keys, MusicBrainz mirror) |

Lidarr paths to redirect: `/artist/:mbid` to `/music/artist/:mbid`; `/album/:mbid`; `/add/search?term=`;
`/artisteditor`; `/albumstudio`; `/unmapped`; `/wanted/*`, `/activity/*`, `/calendar`, `/settings/*`,
`/system/*` to the shared pages.

## 7. Requests

Behaviour follows [requests-and-users](requests-and-users.md).

- Discover gains music search (MusicBrainz) and a music row from the library and lists.
- A request is for an artist (with a monitor option) or one album. Permissions: Request Music, Auto-approve Music.
  Quota: albums per period; an artist request counts the albums it would monitor, shown before sending.
- Approval adds the artist if needed, monitors the albums and searches. Status is calculated from files and
  downloads, as for movies and series; the requester is notified when available.

## 8. Migration from Lidarr

The owner enters Lidarr's URL and API key. A preview lists what will come across: root folders, quality, metadata,
release and delay profiles, custom formats, naming, tags, import lists and exclusions, artists, monitoring, chosen
releases, history and blocklist. Files are matched **in place** using Lidarr's track mapping; nothing is renamed,
retagged or moved. Unmatched items are listed. Running it again adds only what is new. Indexers move through
[indexers](indexers.md).

## 9. Jobs and events

Schedules are editable ([platform](platform.md)). There is no periodic search of all missing albums; RSS finds new
releases, and "Search missing" is manual.

| Task | Default |
|---|---|
| `music.refreshArtists` | daily, only artists due |
| `music.rescanFolders` | daily |
| `music.importLists` | 5 minutes; each list has its own minimum |
| RSS sync, download tracking, housekeeping, recycle bin, backup | shared |
| `music.watchFolders` | on file system change, debounced |

Events: the pipeline's, with `mediaType: music`; added `artist.added`, `artist.removed`, `album.removed`,
`track.retagged`. Media server refresh targets music libraries (Plex, Jellyfin, Emby, Subsonic).

Health: `fpcalc` or AcoustID key missing while fingerprinting is on; MusicBrainz unreachable; root folder missing;
plugin failing.

## 10. Acceptance tests

| # | Test |
|---|---|
| 1 | Add an artist by MBID: albums match the metadata profile; "Latest" monitors exactly one |
| 2 | Upstream parser, quality and identification cases pass or are on a shrinking skip list |
| 3 | A well-tagged FLAC album imports to the right release; a folder with a wrong extra track is blocked with reasons |
| 4 | With tag writing on and a seeding torrent: after import and retag the torrent rechecks at 100% |
| 5 | MP3-320 upgraded by FLAC: old files reach the recycle bin after the new ones are in place; an incomplete release removes no tracks |
| 6 | A discography release maps to all covered albums and blocks a second grab of any of them |
| 7 | Under load the MusicBrainz limiter never exceeds 1 request a second across app and worker |
| 8 | Library import and Lidarr migration change no file before the user confirms; migration changes none at all |
| 9 | Lidarr page URLs open the same items; recorded Lidarr API calls give the same shapes |
| 10 | A request is approved, downloaded and reported available; a request over quota is refused |
| 11 | Roksbox, WDTV and Kodi output matches upstream samples |
| 12 | Import script exit codes 0, 2, 3 and 1 behave as section 3.6 |
| 13 | A test plugin supplies an indexer, a list, a notification and a metadata file |

## 11. Open items

Decisions for the user: None.

To verify before building: None.
