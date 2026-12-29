# Design: subtitles

Status: **proposed** · Issue: [#748](https://github.com/Fouchger/Castrarium/issues/748) ·
Based on: [target architecture](target-architecture.md) (T4), [download pipeline](download-pipeline.md),
[platform](platform.md)

## 1. Purpose, source and status

Find, download, keep in step and upgrade subtitle files for movies and episodes in the library.

Source: **Bazarr** `5406d98d5e`. Today Castrarium only keeps subtitle files which arrive with a download
(`internal/mediamanage/files.go`, `ImportExtras`), counts them (`internal/httpapi/movie_copies.go`) and reads
embedded tracks (`internal/mediainfo/probe.go`). Everything else below is work to do.

Start: after the gate in the [team plan](../team/README.md). Stage 5 of the target architecture.

Bazarr keeps copies of the Sonarr and Radarr libraries and syncs them. Subtitles read our own library instead.

## 2. Features

Read from `bazarr/api`, `bazarr/subtitles`, `bazarr/app`, `frontend/src/Router/index.tsx` and `frontend/src/pages`.
Status is `Build` unless said.

| Area | Feature | Status |
|---|---|---|
| Languages | Enabled languages; custom language codes; "language equals" mappings | Build |
| Profiles | Basic profile: items with language, forced, hearing-impaired (no, only, exclude), audio include or exclude; cutoff item or "any" | Build |
| Profiles | Enhanced profile: groups with AND or OR; cutoff group | Build |
| Profiles | Must contain, must not contain, keep original format | Build |
| Profiles | Default profile for new series and movies; pick by tag; remove by tag; mass edit | Build |
| Profiles | Treat HI extension, undefined audio language, undefined embedded language | Build |
| Existing subtitles | Index external files and embedded tracks; ignore PGS, VobSub, ASS; treat embedded as present | Build |
| Search | Automatic search for missing subtitles; on import of a file | Build |
| Search | Adaptive search | Build |
| Search | Manual search with score and match list; download a chosen result | Build |
| Search | Search one series, season, episode or movie; search all wanted | Build |
| Search | Minimum score for episodes and movies; hash matching; use scene name; skip hashing; providers at the same time | Build |
| Search | Upgrade downloaded subtitles; include manual and translated | Build |
| Providers | All providers in `custom_libs/subliminal_patch/providers` (64 modules), including embedded extraction and Whisper | Build, phased: OpenSubtitles.com, embedded and Whisper first, then the rest |
| Providers | Per-provider credentials; throttling with reset; download limits; history per provider | Build |
| Providers | Anti-captcha services (anticaptcha, deathbycaptcha, captchaai) | Build |
| Providers | AniDB and AniList matching helpers (`refiners`) | Build |
| Files | Folder: beside the video, a relative or an absolute folder; HI extension; M.49 region tags | Build |
| Files | Convert to UTF-8; chmod; `.strm` support | Build |
| Files | Upload a subtitle by hand, delete, view contents, guess language and episode from a file name | Build |
| Processing | Modifications: remove HI, remove tags, emoji, OCR fixes, common fixes, fix uppercase, colour, reverse RTL, frame rate, time shift, two-point fit | Build |
| Processing | Audio sync with ffsubsync **and** LAPSE; score thresholds; excluded providers and languages; all options | Build |
| Processing | Translate (Google, Gemini, Lingarr, OpenAI-compatible); translate as fallback | Build |
| Processing | Custom post-processing command | Build (administrators only) |
| Processing | External webhook after download (with basic authentication), including Autopulse | Build |
| Blocklist | Blocklist a subtitle, delete it and search again; remove entries | Build |
| History | Per item and global, with actions; statistics chart | Build |
| Wanted | Missing subtitles list, series and movies | Build |
| Notifications | Apprise notifiers with `{bazarr_…}` placeholders; "do not notify manual actions" | Build |
| Media servers | Plex and Jellyfin item refresh or library update; set the "added" date in Plex | Build |
| Webhooks in | Plex play event searches that item; Sonarr and Radarr webhooks | Build |
| API | Bazarr's API for outside tools | Build (section 5.2) |
| Sonarr, Radarr | Only monitored, excluded tags, excluded series types, exclude season 0 | Build |
| Sonarr, Radarr | Connections, sync, SignalR, path mappings | Replaced: one library and one set of mounts give the same result with no copy to keep in step |
| System | Jobs queue (cancel, move to front), tasks and schedules, logs, backups, health, releases, sign-in, API key, proxy, UI settings, global search | [Platform](platform.md) |
| System | Announcements, analytics | Not doing: they call Bazarr's own services |
| System | Self-update | Not doing: Castrarium's updater replaces it |
| Onboarding | Guided tour of the subtitle setup | Build |

## 3. Behaviour

### 3.1 Container and worker

`castrarium-subtitles` is optional, and is created by the [controller](platform.md). It holds no state and no
database. The media library is mounted **read only**, at the same paths as in the worker. **Only the worker writes
files.**

| Call (worker to container, shared secret header) | Request | Answer |
|---|---|---|
| `GET /health` | | version, provider names and the settings fields each needs |
| `POST /search` | video path, type, title, year, season, episode, ids, scene name, fps; languages; providers with settings; anti-captcha and proxy settings | candidates: `provider`, `id`, `language`, `forced`, `hi`, `release_info`, `uploader`, `score`, `score_out_of`, `matched`, `not_matched`; errors per provider with a class |
| `POST /download` | provider, candidate id, settings | file name, bytes |
| `POST /sync` | video path, subtitle bytes, engine, options | bytes, offset, frame-rate factor, or refused with reason |
| `POST /mods` | subtitle bytes, language, modifications | bytes |
| `POST /translate` | bytes, from, to, engine settings | job id, then bytes |
| `POST /extract` | video path, track id | bytes |
| `POST /notify` | Apprise URLs, title, body | result per URL |
| `POST /test` | `lapse`, `translator`, `webhook` or provider settings | ok or error |

- Error classes are those Bazarr throttles on (`too_many_requests`, `download_limit`, `service_unavailable`,
  `api_throttled`, `parse_error`, `timeout`, `authentication`, `configuration`, `forbidden`, `ip_blocked`). The
  durations, including the per-provider exceptions, come from `bazarr/app/get_providers.py`. The worker applies
  them, so throttles survive a restart.
- Scoring stays in the container (`subliminal_patch/score.py`), so upstream's tests apply unchanged. Episode
  maximum 360, movie 180, without the hash weight.
- If the container is down, subtitle commands fail with a health warning. Nothing else is affected.

The app never calls the container. A manual action queues a row in the shared `command` table
([platform](platform.md)); the worker runs it and the screen receives the result by server-sent event.

### 3.2 What is missing

Recalculated when a file is added or removed, a subtitle changes, a profile or its assignment changes, or the
language mappings change. The rules are those of `bazarr/subtitles/indexer/profile_requirements.py`; port its
tests first.

1. Start with the profile's items. Drop "audio exclude" items whose language is an audio track; drop "audio only
   include" items whose language is not.
2. Existing = external files plus embedded tracks (if embedded count), expanded by language mappings.
3. A hearing-impaired file satisfies a normal item unless the item excludes HI.
4. Basic profile: if the cutoff item is satisfied, nothing is missing.
5. Enhanced profile: a group is satisfied when all (AND) or one (OR) of its items are. A group with no items left
   is satisfied. The cutoff is a group id, `65535` for any group, or none.

Unmonitored items, excluded tags, excluded series types and season 0 are skipped by automatic tasks when those
settings are on.

### 3.3 States

A wanted entry exists only while a subtitle is missing.

```mermaid
stateDiagram-v2
  [*] --> missing: calculation finds it
  missing --> searching: task or user
  searching --> missing: nothing at or above the minimum score
  searching --> downloading: best candidate chosen
  downloading --> missing: download failed
  downloading --> processing: bytes received
  processing --> [*]: file written, entry removed
  missing --> [*]: no longer wanted
```

- Failed attempts store the first and latest time per language. Adaptive search: search every run for
  `adaptive_searching_delay` (3 weeks) after the first failure, then only when `delta` (1 week) has passed since
  the last. A manual search ignores this.
- Automatic search takes the highest score at or above the minimum (episodes 90%, movies 70%), skipping
  blocklisted `provider` + `id`.
- Whisper is used as a fallback for automatic, single-series and on-import searches as its three settings say.
  Translation from the fallback source language is tried when that setting is on.

### 3.4 Writing a subtitle

Apply automatic modifications, then sync if enabled and the score is under the threshold, then:

1. Refuse a target inside the download root or a torrent's save path (pipeline invariant 1).
2. The root folder must exist and be the expected mount (invariant 6).
3. Name: `<video name>.<language>[.<hi extension>|.forced].<ext>`; custom languages and M.49 tags as settings say.
4. Write to a temporary name, then rename. A replaced subtitle goes to the recycle bin first (invariant 7).
5. Insert `subtitle_file` and `subtitle_history`, set permissions, emit `subtitle.downloaded`.
6. Run the post-processing command, if enabled and the score is under its threshold.

Permission and post-processing errors are warnings. A subtitle the user added is never replaced by an automatic
task. Upgrades replace only files recorded in history as downloaded by us.

**Post-processing command.** Only an administrator can set it, behind a warning that it runs as the worker. It runs
in the worker with a time limit, output logged. Placeholders, as `utilities/post_processing.py`: `{{directory}}`,
`{{episode}}`, `{{episode_name}}`, `{{subtitles}}`, `{{subtitles_language}}`, `{{subtitles_language_code2}}`,
`{{subtitles_language_code3}}` (and their `_dot` forms), `{{episode_language}}`, `{{episode_language_code2}}`,
`{{episode_language_code3}}`, `{{score}}`, `{{subtitle_id}}`, `{{provider}}`, `{{uploader}}`, `{{release_info}}`,
`{{series_id}}`, `{{episode_id}}`, `{{name}}`. Values are shell-quoted.

**LAPSE.** Either a LAPSE server URL (`/api/version`, `/api/sync`, the media mounted at the same path) or an
executable path inside the container. LAPSE is not bundled.

**`.strm`.** When enabled, library scans accept `.strm` files, and embedded tracks and hashes are read from the
address inside.

### 3.5 Upgrades

Candidates: history entries from the last `days_to_upgrade_subs` (7) whose score is more than 3 below the maximum,
whose file still exists, and whose language is still wanted. A new result must beat both the old score and the
minimum (`bazarr/subtitles/upgrade.py`, `_upgrade_minimum_score`).

### 3.6 Video file replaced or removed

- On `media.file_added`: index embedded tracks and any subtitle beside the file, then search at once.
- On `media.file_removed`: delete the rows. The pipeline and `library` decide what happens to the files.
- On rename: `library` moves subtitles with the video and updates paths.
- One file holding several episodes has one set of subtitles, shown on each episode.

## 4. Data

Video files are `movie_file` and `episode_file` ([series](series.md), [data-model](data-model.md)). "Item" below
means exactly one of `movie_file_id`, `episode_file_id`.

| Table | Columns |
|---|---|
| `subtitle_settings` | one row: `settings JSONB` (Bazarr's `general`, `subsync`, `translator`, `embeddedsubtitles`, anti-captcha, post-processing and webhook keys); enabled languages; mappings; default profile per media type; tag rules. Secrets encrypted |
| `subtitle_profile` | `id`, `name` unique, `type` (`basic`, `enhanced`), `items JSONB` (`id`, `language`, `forced`, `hi`, `audio_exclude`, `audio_only_include`), `groups JSONB` (`id`, `operator`, items), `cutoff INT NULL`, `must_contain TEXT[]`, `must_not_contain TEXT[]`, `original_format BOOL`, `tag` |
| `movie_library`, `series_library` | `subtitle_profile_id INT NULL REFERENCES subtitle_profile ON DELETE SET NULL` |
| `subtitle_provider` | `name` PK, `enabled`, `settings JSONB` (encrypted, masked by the API), `throttled_until`, `throttle_reason`, `failure_count` |
| `subtitle_file` | `id`, item, `language`, `forced`, `hi`, `path NULL`, `embedded_track_id NULL`, `size`; unique per item on path or track plus language, forced, hi |
| `subtitle_wanted` | item, `language`, `forced`, `hi`, `first_attempt_at`, `last_attempt_at` |
| `subtitle_history` | `id`, `movie_id` or `episode_id`, `action`, `description`, `language`, `provider`, `score`, `score_out_of`, `subs_id`, `subtitle_path`, `video_path`, `matched TEXT[]`, `not_matched TEXT[]`, `upgraded_from_id`, `created_at` |
| `subtitle_blocklist` | `id`, `movie_id` or `episode_id`, `provider`, `subs_id`, `language`, `created_at` |
| `subtitle_search_result` | `command_id`, `candidates JSONB`, `expires_at` (1 day) |
| `subtitle_notifier` | `name` PK, `enabled`, `url` (encrypted) |

History `action`: 0 delete, 1 download, 2 manual, 3 upgrade, 4 upload, 5 sync, 6 translated, 7 extracted
(`frontend/src/components/bazarr/HistoryIcon.tsx`).

## 5. API

### 5.1 Castrarium

Under `/api/v1/subtitles`. Reading needs library view; changes need "Manage library"; settings need settings
permission ([requests-and-users](requests-and-users.md)).

| Method and path | Does |
|---|---|
| `GET/PUT /settings`; `POST /settings/test` | Settings; test LAPSE, translator, webhook, notifier |
| `GET /languages` | All and enabled languages |
| `GET/POST /profiles`, `GET/PUT/DELETE /profiles/{id}` | Profiles |
| `PUT /assign` | `{type, ids[], profileId}` |
| `GET /providers`, `PUT /providers/{name}`, `POST /providers/reset` | Providers and throttle state |
| `GET /movies/{id}`, `GET /series/{id}` | Files, missing and profile for the item |
| `GET /wanted?type=movie\|episode` | Paged missing list |
| `POST /commands` | `search`, `searchWanted`, `manualSearch`, `download`, `scanDisk`, `sync`, `mods`, `translate`, `extract`; answers the command id |
| `GET /commands/{id}/results` | Manual search candidates |
| `POST /upload`; `POST /info` | Multipart upload (extension and size checked); guess language and episode |
| `DELETE /files/{id}`, `GET /files/{id}/content` | Delete to recycle bin; view text |
| `GET /history`, `GET /history/stats` | History and chart data |
| `GET/POST/DELETE /blocklist` | Blocklist; `POST` also deletes the file and searches again |
| `GET /badges` | Wanted and throttled-provider counts |

File routes take ids, never paths.

### 5.2 Bazarr compatibility

Served under `/bazarr/api` ([api-and-urls](api-and-urls.md)) with Bazarr's paths, parameters and payloads, and the
Castrarium API key accepted as `X-API-KEY` or `apikey`. `sonarrSeriesId`, `sonarrEpisodeId` and `radarrId` are our
library ids.

Resources: `badges`, `episodes` (with `blacklist`, `history`, `subtitles`, `wanted`), `movies` (with `blacklist`,
`history`, `subtitles`, `tags`, `wanted`), `series` (with `tags`), `history/stats`, `providers` (with `episodes`,
`movies`), `subtitles` (with `contents`, `info`), `files` (with `sonarr`, `radarr`, restricted to root folders),
`plex/*`, `jellyfin/*`, `system/*` (those in section 2 as `Build`), `webhooks/plex|sonarr|radarr`.
Announcement routes answer an empty list.

## 6. Screens

Inside the Sonarr shell ([frontend](frontend.md)). Movies and Series gain subtitle information; the other Bazarr
pages sit in the shared menus.

| Screen | Route | Content and actions |
|---|---|---|
| Movie, series details | existing pages | Badges per file and episode (present, missing, embedded); menu per badge: sync, modify, translate, extract, delete, blocklist; buttons: search, manual search, upload, history, profile |
| Manual search | modal | Score, language, HI, forced, provider, uploader, release, matched and not matched; download |
| Library mass edit | select mode | Set subtitle profile; search; sync; modify |
| Wanted > Subtitles | `/wanted/subtitles` | Movies and episodes tabs; search one or all |
| Activity > Subtitle history | `/activity/subtitles` | Action filter; blocklist from a row |
| Activity > Subtitle blocklist | `/activity/subtitles/blocklist` | Remove one or all |
| Statistics | `/system/statistics/subtitles` | Downloads per day, by action, provider, language |
| System > Providers | `/system/subtitle-providers` | State, throttle reason and time, reset |
| Settings > Subtitles | `/settings/subtitles` | Tabs: Languages (enabled, mappings, profiles, defaults, tags); Providers (enabled, credentials, anti-captcha, metadata helpers); Files; Search; Processing (modifications, sync, post-processing, translation); Notifications; Integrations (webhook, Plex, Jellyfin) |
| Setup tour | on first open | Languages, profile, providers, first search |

Bazarr paths the redirect layer must map:

| Bazarr | Here |
|---|---|
| `/series`, `/series/:id`, `/movies`, `/movies/:id` under the `/bazarr` base | the series and movie pages |
| `/wanted/series`, `/wanted/movies` | `/wanted/subtitles` |
| `/history/series`, `/history/movies`, `/history/stats` | `/activity/subtitles`, statistics |
| `/blacklist/series`, `/blacklist/movies` | `/activity/subtitles/blocklist` |
| `/settings/*`, `/system/providers` | the matching tabs above |

## 7. Jobs, events and notifications

All run through the shared scheduler and `command` table; schedules are editable.

| Task | Default | Does |
|---|---|---|
| `subtitles.searchWanted.series`, `.movies` | every 6 hours | Search everything due |
| `subtitles.upgrade` | every 12 hours | Section 3.5 |
| `subtitles.scanDisk.series`, `.movies` | daily | Re-index external and embedded subtitles |
| `subtitles.pruneResults` | daily | Delete old search results |

At most `concurrent_jobs` subtitle commands, one per item; syncs limited by `concurrent_syncs`.

Events consumed: `media.file_added`, `media.file_removed`, `media.removed`. Emitted: `subtitle.downloaded`
(consumers: media server refresh and added date, webhook, Connect, notifiers), `subtitle.failed` (history).
Notifiers are delivered through the shared delivery queue ([notifications](notifications.md)) by `POST /notify`,
with Bazarr's title, body and `{bazarr_series_…}`, `{bazarr_episode_…}`, `{bazarr_movie_…}` placeholders
(`app/notifier.py`). Connect also gains an `On Subtitle Downloaded` trigger.

Health checks: container unreachable; no provider enabled while items are wanted; all providers throttled.

## 8. Acceptance tests

| # | Test |
|---|---|
| 1 | Upstream's profile requirement cases give the same missing lists (basic and enhanced) |
| 2 | A movie with profile `en, cutoff en` imported: an English file appears beside it and in history, and the media server is refreshed |
| 3 | Embedded English track with embedded counted: nothing wanted; with PGS ignored and the track PGS: wanted |
| 4 | Provider answers 429: throttled for the listed time, still throttled after a worker restart; reset works |
| 5 | Adaptive search: a language first failed 4 weeks ago and last tried 2 days ago is skipped; 8 days ago is searched |
| 6 | A user's own subtitle is never replaced by search or upgrade |
| 7 | Target inside the download root is refused; the container cannot write to the library |
| 8 | Container stopped: imports still succeed; health warns; search resumes when it returns |
| 9 | Manual search, download, blocklist, search again gives a different subtitle |
| 10 | Settings responses contain no provider password or key |
| 11 | ffsubsync and LAPSE each correct a shifted file; a refused sync leaves the original |
| 12 | Post-processing receives every placeholder; a file name with quotes and `;` runs nothing extra; a non-administrator cannot set it |
| 13 | Recorded Bazarr API calls give the same response shapes |
| 14 | A Plex `media.play` webhook queues a search for that item only |

## 9. Licences

Bazarr's own code is GPL-3.0 (`THIRD_PARTY_LICENSES/bazarr`). The container image includes libraries vendored in
`libs/` and `custom_libs/`; each needs a `NOTICE.md` row before it is copied. Seen in package metadata at the
commit: ffsubsync MIT, guessit LGPL-3.0-or-later, babelfish BSD-3-Clause, knowit MIT, auditok GPL-3.0,
deep_translator MIT, enzyme MIT, pysubs2 MIT, rarfile ISC, srt MIT; fese ships a GPL-3.0 licence file. Install
ordinary packages from the package index at pinned versions; vendor only the patched ones.

The three vendored libraries without a licence file were checked on 2026-12-29. All are compatible with GPL-3.0;
copy their licence texts into `THIRD_PARTY_LICENSES`.

| Library | Licence | Source |
|---|---|---|
| `subliminal` | MIT, Antoine Bertin | Its `__init__.py` and <https://github.com/Diaoul/subliminal> (`LICENSE`) |
| `subliminal_patch`, `subzero` | MIT, Hannes Tismer, with parts by Bram Walet | They come from <https://github.com/pannal/Sub-Zero.bundle> (`LICENSE`); Bazarr's changes are GPL-3.0 |
| `subliminal/converters/opensubtitles.py` | BSD-3-Clause, the BabelFish authors | The file's header |

## 10. Open items

Decisions for the user: None.

To verify before building: none (licences checked, section 9).
