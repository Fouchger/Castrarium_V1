# Design: Grabber, cross-seed and seeding rules

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#665](https://github.com/Fouchger/Castrarium/issues/665) · Owner: Developer 1

## 1. Purpose, sources, status

Act on a release the moment it is announced, seed what we already have on other trackers, and manage how torrents
seed and are cleaned up.

| Part | Source | Commit | Runs in |
|---|---|---|---|
| Announces, feeds, lists, filters, actions, release log | autobrr (GPL-2.0 or later) | `a6a71cb` | grabber; downloads and pushes carried out by app |
| Cross-seed | cross-seed (Apache-2.0) | `15a2091` | grabber finds; app decides; worker injects |
| Seeding limits, tags, cleanup | qbit_manage (MIT), with Radarr's safety | `79fcc89` | worker |

The Grabber has no access to qBittorrent and never imports. The app carries out every torrent add
([pipeline](download-pipeline.md)). The [safety invariants](download-pipeline.md) (section 7) hold.

Today (`internal/grabber`): a hand-typed announce pattern per network, title and size filters, its own qBittorrent
adds, size-only cross-seed (off), tracker rules with no API (#667) and an aggregated feed at `/torznab/api`. The
design below is the target.

## 2. Features

### autobrr

| Feature | State | Issue |
|---|---|---|
| Tracker definitions (128 YAML files, 8 multi-line) and custom networks | Partial (custom only) | #674 |
| IRC: server password, SASL, NickServ, invite, bot mode, TLS options, channels, announcers, bouncer, proxy | Partial | #671 |
| Health, reconnect, restart, live changes, send command, view messages, process a pasted line | Partial | #671, #570 |
| Matrix announce networks | Build | none |
| Feeds: Torznab and RSS | Build | #674 |
| Lists: Radarr, Sonarr, Lidarr, Readarr, Whisparr, Sportarr, Trakt, MDBList, Metacritic, Steam, AniList, plain text | Build | #674 |
| Wanted-titles filter from our own library | Build | #674 |
| Filters (3.3): create, edit, copy, enable, import, export, test; regex playground | Partial | #674 |
| Priority, delay, max downloads, duplicate profiles, smart episode | Build | #674 |
| External filters: webhook and program | Build | #674 |
| Extra size, uploader and record label lookup through the tracker's API | Build | #674 |
| Actions: Castrarium, add to qBittorrent, outside *arr, webhook, program, watch folder, test | Build | #674, #760 |
| Actions for other torrent clients | Not doing: qBittorrent only | |
| Actions for NZB clients, Newznab feeds | Not doing: no Usenet | |
| Release log, retry, delete, clean-up schedules | Build | #674 |
| Dashboard with all widgets, editable layout | Build | #674 |
| Notifications and notification inbox | Build: [notifications](notifications.md) | #674 |
| Proxies, API keys | Build | #671 |
| autobrr API | Build | none |
| Accounts, sign-in, OIDC, logs | [platform](platform.md) | |
| Self-updater | Not doing: ours replaces it | |

### cross-seed

| Feature | State | Issue |
|---|---|---|
| Search for torrents in the client, `.torrent` folders and data folders | Partial (client only) | #669 |
| File-tree matching: strict, flexible, partial | Build | #669 |
| Pre-filters and release checks | Build | #669 |
| Linking: hardlink, symlink, reflink, reflink or copy; several link folders, flat or per tracker | Build | #669 |
| Inject, recheck, resume; save the `.torrent` instead | Build | #669 |
| Two-step download links | Build | #652 |
| RSS, scheduled search, search on completion, announce matching | Partial | #669 |
| Season packs from single episodes | Build | none |
| Retry, remembered decisions, torrent cache, jobs | Build | #669 |
| Notification webhooks | Build | #669 |
| cross-seed API | Build | none |
| Deluge, rTorrent, Transmission | Not doing: qBittorrent only | |

### qbit_manage

| Feature | State | Issue |
|---|---|---|
| Share limit groups with priority and filters | Partial | #667, #673 |
| Minimum seeding time, seeds and inactivity; upload limits and throttling | Build | #673 |
| Pause on limit | Build (broken on qBittorrent 5) | #668 |
| Tags: tracker, tracker error, stalled, private, no hardlinks | Build | #673 |
| Categories from save path; delayed category change; forced automatic management | Build | #673 |
| Remove unregistered; recheck and resume | Build | #673 |
| Recycle bin; orphaned files; keep `.torrent` files | Build | #673 |
| Schedules, dry run, run now, run log, run on chosen hashes | Build | #673 |
| `config.yml` import, export, backup and restore | Build | none |
| qbit_manage API | Build | none |
| Notifications per run and task | Build: [notifications](notifications.md) | |
| Its own web UI and command line | Replaced by these screens and the API | |

## 3. Behaviour

### 3.1 Sources of announces

- **IRC:** one connection per network with states `disabled`, `connecting`, `registering`, `identifying`,
  `joining`, `monitoring`, `unhealthy`, `backoff`, `error`. Port `irc/handler.go`, `state_machine.go`,
  `health_monitor.go`. Read deadline and client PING; backoff resets after success; nick in use and join errors
  are reported, not looped; colour codes are stripped; only listed announcers count. The read loop only parses and
  queues. Changes take effect within seconds (Redis wake, plus a 30 s poll).
- **Matrix:** homeserver, sign-in by device flow or access token, rooms and announcers; then the same parsing.
- **Feeds:** `url`, type (Torznab, RSS), `interval`, `timeout`, `max_age`, `categories`, `cookie`, `api_key`,
  download type (torrent, magnet), `max_pages`, process order, cache days. Seen items are remembered.
- **Lists:** fetch titles on a schedule and write them into chosen filters' title or album fields. Fields: type,
  source (our library or an outside instance, URL, key), `match_release`, included and excluded tags, include
  unmonitored, alternative titles, year, skip clean-up. Trakt uses the owner's own app key. Presets that upstream
  serves from its own host are offered as ordinary list URLs that read the original source.

### 3.2 Announce to action

1. Parse with the definition (one line, or several collected per announcer) into name, size, category, uploader,
   freeleech and ids; build `infoUrl` and `downloadUrl` from templates and settings.
2. Parse the release name with `internal/core/release`.
3. Try enabled filters for that source, highest priority first. The first match wins; each failure keeps reasons.
4. Duplicate profile, smart episode, max downloads, extra lookups, external filters, then `delay`.
5. Run the filter's actions in order. Each records its own status and can be retried.

| Action | Behaviour |
|---|---|
| Castrarium (default) | `POST /api/v1/release/push` |
| Add to qBittorrent | `POST /api/v1/release/add` with the options below; the app adds it as `media_type = none`: tracked, under seeding rules, never imported, adoptable |
| Radarr, Sonarr, Lidarr, Readarr, Whisparr, Sportarr | Push to an **outside** instance (URL, key, download client name), as autobrr does |
| Webhook | `webhook_host`, `method`, `data` with macros, `headers`, `type` |
| Program | `exec_cmd`, `exec_args` with macros; runs in the scripts container ([platform](platform.md) 3.2) |
| Watch folder | Save the `.torrent` into a folder outside every library root |
| Test | Records only |

Add options: `category`, `tags`, `save_path` and `download_path` (never inside a library root), `paused`,
`content_layout`, `first_last_piece_prio`, `skip_hash_check` (refused when any of the torrent's files already exists at the save path; every add, checked or not, follows [pipeline](download-pipeline.md) 5.1 "Adding a torrent never overwrites"), `ignore_rules`, `priority`, `limit_upload_speed`,
`limit_download_speed`, `limit_ratio`, `limit_seed_time`, `ratio_group`, and reannounce (`skip`, `delete`,
`interval`, `max_attempts`; carried out by the worker). Reannounce `delete` is bound by
[pipeline](download-pipeline.md) invariant 2: it removes a never-imported download only when the tracker reports it
unregistered, and marks it `failed`.

Program actions and filters are admin only, off until switched on in settings with a warning, run without a shell
and with a timeout.

Push body: `title`, `downloadUrl`, `magnetUrl`, `infoUrl`, `infoHash`, `size`, `publishDate`, `protocol`,
`indexerId`, `indexerFlags`, `tmdbId`, `imdbId`, `tvdbId`, `filterId`. The answer is `grabbed`, `pending`,
`rejected` with reasons, or `error`. The app fetches with the indexer's session and only from its hosts, which
include the hosts in the network's definition or the feed. So every network and feed is tied to an indexer.

App unreachable: a retry queue (1,000 rows, 24 hours, backoff 30 s to 15 min), then `push_error`. URLs are never
logged with passkeys (#587).

### 3.3 Filters

A filter belongs to one or more networks or feeds. Empty means "any".

| Group | Fields |
|---|---|
| General | `name`, `enabled`, `priority`, `delay`, `min_size`, `max_size`, `max_downloads` with unit (minute to ever) and window (fixed, rolling), `announce_types`, duplicate profile |
| Names | `match_releases`, `except_releases`, `match_release_groups`, `except_release_groups`, `match_release_tags`, `except_release_tags`, `match_description`, `except_description`, with `use_regex` switches |
| Movies and series | `shows`, `seasons`, `episodes`, `smart_episode`, `years`, `months`, `days`, `resolutions`, `codecs`, `sources`, `containers`, `match_hdr`/`except_hdr`, `match_other`/`except_other` |
| Music | `artists`, `albums`, `match_release_types`, `formats`, `quality`, `media`, `perfect_flac`, `log`, `log_score`, `cue`, record labels |
| Advanced | categories, uploaders, languages, tags (any or all), `origins`, `scene`, `bonus`, `freeleech`, `freeleech_percent`, seeders and leechers ranges, **wanted only** |
| External | ordered webhooks or programs: expected status, retries, on error continue or reject |

- Wildcards and macros behave as autobrr's (`domain/filter.go`, `domain/macros.go`), proven by its tests.
- Regular expressions are checked on save and run with a timeout.
- **Wanted only:** the release must match a title in the app's `GET /grabber/wanted` list (monitored and missing
  or below cutoff, with alternative titles), refreshed every minute. The app still decides.
- A filter only narrows. For the Castrarium action the [decision rules](decision-engine.md) still decide.

### 3.4 Cross-seed

The pipeline design (5.6) sets the safety rules.

1. **Searchees**, from `GET /crossseed/searchees`: completed downloads; and, when configured, `.torrent` folders
   and data folders (depth `maxDataDepth`), which the worker scans read-only.
2. **Search** every chosen indexer that lacks it, through its Torznab feed within its limits (`searchLimit`,
   `delay`, `excludeRecentSearch`, `excludeOlder`, `searchCadence` at least daily). RSS (`rssCadence`, 10 minutes
   to 2 hours), announces and completion calls are matched the same way.
3. **Pre-filter:** `includeSingleEpisodes`, `includeNonVideos`, block list, group, resolution, source, proper or
   repack, and size within `fuzzySizeThreshold` (0.02).
4. **Decide** (app, after fetching the `.torrent`; port `decide.ts` with all its results).
5. Mode `strict` needs equal names and sizes; `flexible` (default) allows renamed files and folders of equal
   size; `partial` allows missing files down to the minimum ratio.
6. **Season packs:** when enough episodes are held (`seasonFromEpisodes` ratio), group them as one searchee and
   match season packs against it, downloading only the missing files into the link folder.
7. **Act:** `inject` (default) or `save` the `.torrent` to the output folder.
8. **Inject** (worker): link into a link folder that is inside no torrent's save path and no library root; add
   stopped with the `linkCategory` (or the source's, with `duplicateCategories`) and tag `cross-seed`; recheck;
   start at 100%. A partial or season match starts when the missing amount is within `autoResumeMaxDownload`
   (ignoring non-relevant files if set), writing only in the link folder; otherwise it stays paused. A failed
   recheck removes the torrent and links. `skipRecheck` skips the check only for an exact name-and-size match;
   nothing has then been verified, so every file is a copy, never a link.
   Before a torrent with missing files is started or left paused, every file touching any piece the check did not pass
   (because a file is missing, or present with the right size and different content) is replaced by a copy, so
   qBittorrent can never write through a link into the source or the library.
9. The record is `kind = cross_seed`, `imported` at 100%, and emits no library events.

`download_failed` and `rate_limited` are retried (`snatchTimeout`, `searchTimeout`); mismatches are not.

### 3.5 Share limit groups

A torrent joins the first enabled group, by ascending `priority`, whose filters all match.

| Field | Meaning |
|---|---|
| `include_all_tags`, `include_any_tags`, `exclude_all_tags`, `exclude_any_tags`, `categories`, `indexers`, `min_torrent_size`, `max_torrent_size` | Membership |
| `max_ratio`, `max_seeding_time`, `max_last_active` | Any one met means the limit is reached |
| `min_seeding_time`, `min_num_seeds`, `min_last_active` | Floors: no limit counts until all are met |
| `cleanup`, `share_limit_action` | Remove, or qBittorrent's action (default, stop, remove without files, super seeding) |
| `limit_upload_speed`, `upload_speed_on_limit_reached`, `reset_upload_speed_on_unmet_minimums` | Speeds and throttling |
| `enable_group_upload_speed`, `group_upload_speed_exclude_stopped` | Share one upload limit across the group |
| `resume_torrent_after_change`, `add_group_to_tag`, `custom_tag` | Housekeeping |

- `-1` means no limit; `-2` means qBittorrent's global one.
- With no group, the indexer's `seed_ratio` and `seed_time` (`pack_seed_time` for packs) apply, then pause. With
  neither, nothing happens.
- A tracker's required minimum from the release is a floor no rule can lower.
- Limits are also set on the torrent so they hold while the worker is down; qBittorrent is never told to remove
  files.
- Removal follows pipeline 5.4. "Shared" is checked by file path across every torrent. Shared data is kept.

### 3.6 Maintenance tasks

Each has `enabled`, `dry_run` (on at first), a schedule (interval or cron), and a run log. All are off by default
and can be run now, on all torrents or chosen hashes.

| Task | Rule |
|---|---|
| Tracker tags and categories | Match tracker patterns; add tags, set a category |
| Category from path | Map save paths to categories, all or uncategorised only; `cat_change` moves one category to another after `delay_minutes` |
| Automatic management | Force it, except on tags listed to ignore. It moves files, so only where [pipeline](download-pipeline.md) invariant 1 allows a move |
| Tracker errors, stalled, private | Add and clear the tag |
| Unregistered | Port the tracker messages; ignore list, grace (10 min), cap (10 per tracker per run). Remove the torrent; mark an unfinished download `failed` so it is searched again. Data follows the removal rule below |
| No hardlinks | Per category: tag `noHL` when the largest file has no link outside the download folders (`exclude_tags`, `ignore_root_dir`, `ignore_category_dir`) and the library records no file from this download, so copies across filesystems are not mistaken |
| Recheck | Recheck paused torrents, smallest first; resume those at 100% |
| Orphaned files | Report (default), or move to the orphaned folder. `min_file_age_minutes` (30), `exclude_patterns`, `max_orphaned_files_to_delete` (50, stop if exceeded), deleted after `empty_after_x_days` |
| Recycle bin | `enabled`, `empty_after_x_days`, `save_torrents`, `split_by_category` |

**Removing data.** Data is removed only as [pipeline](download-pipeline.md) 5.4 and invariant 2 allow: under the
download root, not library-located, not shared. The torrent is removed through qBittorrent. With the recycle bin on, it is removed without
data, then its files are moved to the bin. A file is moved or deleted by orphan or bin handling only when it is
under the download root, in no library root, referenced by no torrent in qBittorrent and by no unfinished download, old enough, and
qBittorrent answered. If any is unknown, nothing happens (pipeline design).

## 4. Data

Target tables. Shared conventions: [data-model](data-model.md).

| Table | Columns |
|---|---|
| `irc_network`, `irc_channel` | `indexer_id`, `definition_id`, `name`, `enabled`, `server`, `port`, `tls`, `tls_skip_verify`, `pass`, `nick`, auth mechanism, account, password, `invite_command`, `use_bouncer`, `bouncer_addr`, `bouncer_replay`, `proxy_id`, `bot_mode`, `settings`, state columns; channel `name`, `password`, `announcers`, `enabled` |
| `matrix_network`, `matrix_room` | `indexer_id`, `homeserver`, `auth_method`, `user_id`, `device_id`, token, state; `room_id`, `announcers` |
| `announce_feed`, `announce_feed_item` | 3.1 fields; seen guid and date |
| `announce_list` | 3.1 fields, `filter_ids`, last refresh and error |
| `announce_filter`, `announce_filter_source` | 3.3, list fields as JSONB; a source row links a filter to one IRC network, Matrix network or feed |
| `announce_filter_external`, `announce_action` | `filter_id`, `position`, `type`, `enabled`, type fields |
| `duplicate_profile` | `name` and a boolean per compared field (release name, hash, title, sub title, year, month, day, source, resolution, codec, container, dynamic range, audio, group, season, episode, website, proper, repack, edition) |
| `announce_release`, `announce_action_status` | source, filter, name, parsed fields, `download_url` (encrypted), filter status, rejections; per action: status, attempts, next attempt, `download_id` |
| `release_cleanup_job` | `name`, `enabled`, schedule, age, statuses, last run |
| `crossseed_settings`, `crossseed_searchee`, `crossseed_candidate` | 3.4 options; source kind and files; indexer, guid, info hash, decision, attempts, `download_id` |
| `share_limit_group`, `maintenance_task`, `maintenance_run`, `recycle_item` | 3.5, 3.6; original path, removed at, delete after |

Secrets are encrypted with the instance key and never returned (#658). Manual runs go through the `command` table.

## 5. API

### Castrarium (`/api/v1`, admin unless noted)

| Route | Purpose |
|---|---|
| `POST /release/push`, `POST /release/add` | App key. Push for a decision; add unmanaged |
| `/grabber/definitions`, `/networks`, `/matrix`, `/proxies` (CRUD; `restart`, `messages`, `command`, `process`, `test`) | Sources. Replaces `/settings/grabber/irc` |
| `/grabber/feeds`, `/lists` (CRUD, `test`, `refresh`), `GET /grabber/wanted` | Feeds, lists, wanted titles |
| `/grabber/filters` (CRUD, `duplicate`, `test`, `export`, `import`), `/duplicate-profiles` | Filters and actions |
| `/grabber/releases`, `/{id}/actions/{actionId}/retry`, `/stats/{activity,volume,heatmap,indexers,filters}`, `/cleanup-jobs`, `/dashboard` | Log and dashboard |
| `/crossseed/searchees`, `/candidate`, `/search`, `/jobs`, `/settings`, `/candidates` | Cross-seed |
| `/seeding/groups`, `/preview`, `/tasks`, `/tasks/{name}/run`, `/runs`, `/orphans`, `/recycle` (restore, empty), `/config` (import, export) | Seeding and maintenance |

### Source APIs (upstream paths and payloads, app key)

| Base | Routes |
|---|---|
| `/autobrr/api` | `actions`, `config`, `downloaders` (the one qBittorrent), `feeds`, `filters`, `irc`, `indexer`, `lists`, `matrix`, `keys`, `logs`, `notification`, `proxy`, `release`, `updates` (our version), `webhook`, `healthz`, `auth` (`X-API-Token`) |
| `/cross-seed/api` and `/api` | `POST webhook` (`infoHash` or `path`, `ignore*`, `includeSingleEpisodes`, `includeNonVideos`; 204), `POST announce` (`name`, `guid`, `link`, `tracker`, `cookie`; 200 injected or exists, 202 incomplete, 204 no match), `POST job` (`rss`, `search`, `updateIndexerCaps`, `inject`, `cleanup`), `GET status`, `GET ping` |
| `/qbit-manage/api` | `run-command` (`commands`, `hashes`, `dry_run`, `skip_cleanup`), `configs...` (the generated `config.yml`, validate, backup, restore), `scheduler`, `schedule`, `logs`, `log_files`, `version`, `health`, `health_details`, `security`, `system/force-reset` |
| `/torznab/api` on the Grabber's port and under `/grabber` | All indexers as one feed (#675, #574) |

Each container's API is served by the app, which hands grabber work to the grabber through the database.

## 6. Screens

In the [shared shell](frontend.md), updated live.

| Page | Content and actions | Upstream URL |
|---|---|---|
| `/downloaders/grabber` | Dashboard: stat tiles (filtered, approved, rejected, errored), activity, volume, heatmap, top indexers, top filters, recent activity, network health; widgets movable and hideable | autobrr `/` |
| `.../networks` | IRC and Matrix: add from a definition, edit, restart, state, messages, command, process line | `/settings/irc`, `/settings/indexers`, `/settings/matrix` |
| `.../feeds`, `.../lists` | Edit, test, refresh now | `/settings/feeds`, `/settings/lists` |
| `.../filters`, `.../filters/{id}` | Tabs General, Movies and TV, Music, Books, Advanced, External, Actions, Notifications, Test; import, export, regex playground | `/filters...` |
| `.../releases` | Filters by status, source, filter; reasons; action retry; clean-up jobs; duplicate profiles | `/releases`, `/settings/releases` |
| `.../settings` | Proxies, API keys, program execution switch, retention | `/settings/...` |
| `.../cross-seed` | Settings, folders, indexers; jobs; library of searchees; candidates and decisions | cross-seed `/`, `/jobs`, `/library`, `/settings` |
| `/downloaders/seeding` | Groups with a preview per torrent; tasks, schedules, dry run, run log; orphans; recycle bin; config import and export | qbit_manage UI |

## 7. Background jobs and events

Schedules are editable; defaults:

| Job | Process | Default |
|---|---|---|
| IRC and Matrix, health | grabber | continuous, check 30 s |
| Feeds | grabber | per feed |
| Lists | grabber | 24 h |
| Push retry | grabber | 30 s |
| Cross-seed search; RSS; indexer capabilities; clean-up | grabber | 1 day; 30 min; 1 day; 1 day |
| Cross-seed inject, recheck; reannounce | worker | 1 min (inject retry 1 h) |
| Data folder scan | worker | 1 day |
| Share limits | worker | 5 min |
| Maintenance tasks | worker | 24 h |
| Release log clean-up | grabber | per job |

Events: `irc.disconnected`, `irc.reconnected`, `irc.unhealthy`, `irc.healthy`, `release.new`, `action.approved`,
`action.rejected`, `action.error`, `list.refresh_success`, `list.refresh_error`, `feed.refresh_success`,
`feed.refresh_error`, `crossseed.injected`, `seeding.removed`, `maintenance.run_started`,
`maintenance.run_finished`, `maintenance.failed`.

## 8. Acceptance tests

1. Every ported definition parses its own `tests` lines.
2. Fake IRC and Matrix servers: sign-in, nick in use, silent disconnect, live configuration change.
3. A test per filter field from autobrr's cases; an invalid regex is refused on save.
4. The same release on two sources is pushed once; `max_downloads` holds across a restart.
5. App down: actions are queued and delivered once. No passkey appears in any log.
6. An add-to-client action creates a `none` download that seeds and is never imported.
7. Same size, different release: rejected. Exact match: seeds with nothing downloaded and nothing written under
   the source save path or a library root. A season pack from episodes downloads only the missing files.
8. Failed recheck: torrent and links removed, source untouched.
9. Ratio met but minimum time not: nothing happens. Both met: the action runs.
10. Orphan and recycle handling leave alone any file in a library root, used by a torrent, used by an unfinished
    download or too new, and do nothing while qBittorrent is unreachable.
11. Dry run changes nothing and lists what it would do.
12. Contract tests for the autobrr, cross-seed and qbit_manage APIs with the calls real clients make.
13. The Grabber holds no qBittorrent credentials.
14. A release whose file names match files already in the download folder is added elsewhere or refused, with and
    without the hash check, for a `.torrent` and a magnet; no existing file changes. A cross-seed partial match
    against a same-size file with different content leaves the source and library files byte-identical.
15. A custom script cannot read `secret.key`, a service token or the database, and cannot write in the download
    root.

## 9. Open items

**Decisions for the user:** None.

**Verify before building:**

- autobrr's list presets and the sources behind those it serves from its own host.
- Request and response bodies of the autobrr and qbit_manage APIs, against their handlers.
- cross-seed's option defaults and ranges (`configSchema.ts`), and qBittorrent 5's share limit actions.
