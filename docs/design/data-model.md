# Design: data model

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777)

## 1. Purpose and sources

The target Postgres schema: every table, its owner, its constraints and how to get there. It is designed for the
finished application; where `internal/db/migrations` (to `0045_connections.sql`) differs, the difference is work.
Area documents say what a column is for; this one says its type and constraints. The [pipeline](download-pipeline.md)
and [decision engine](decision-engine.md) designs win over it. The controller and cfsolver have no database access.

## 2. Rules

### 2.1 Schema

| Rule | Detail |
|---|---|
| Keys | `SERIAL` / `INT`. `BIGSERIAL` for `download`, `download_file`, `event`, `command`, `log_event`, `pending_release`, `announce_release`. A foreign key has the type of its target. Source-shaped APIs ([api-and-urls](api-and-urls.md)) expose these integer ids |
| Times | `TIMESTAMPTZ`; `DATE` for calendar dates. Unknown is `NULL`, never `''` |
| Enums | `TEXT` with `CHECK`. Seerr's numeric statuses stay `SMALLINT` |
| Media type | One vocabulary: `movie`, `series`, `music`, `book` (`download` also `none`). Seerr's API maps `tv` to `series` at the edge |
| Library targets | Separate nullable columns (`movie_id`, `series_id`, …) with a `CHECK` on how many are set. No `item_type` plus `item_id` |
| Tags | One `tag` table. Titles use link tables; settings rows use `INT[]` of tag ids (#727) |
| Id arrays | No foreign key is possible. Deleting a tag, indexer, filter or episode removes its id from every array in the same transaction |
| Indexers | Referenced by `indexer_id`, never by name (#725) |
| Secrets | Encrypted by the application with the instance key file in the config volume, stored as `enc:v1:…` text (also inside `JSONB`). Includes API keys, passwords, cookies, webhook URLs and media server account tokens. Never returned by the API (masked), never indexed or searched. A key that must be looked up also has a hash |
| Settings | One row per area (fixed id) holding `JSONB`. Anything queried or joined is a real column or table |
| Writers | Only `core/library` writes what we have (file tables, `has_file`). Only the status calculation writes `media.status` ([pipeline](download-pipeline.md) 6) |

### 2.2 Migrations

| Rule | Detail |
|---|---|
| Forward only | No down migrations. Rollback is the previous release plus restore of the `update` backup ([platform](platform.md)) |
| Numbers | Next is `0046`. Take the number just before merge ([team plan](../team/README.md)). CI refuses a reused number; the existing duplicates (0024, 0039, 0040, 0044) keep their names |
| Immutable | A merged file is never edited or renamed. `schema_migrations` gains `checksum`; a mismatch stops start-up (#724) |
| Runner | Only `app` migrates, under an advisory lock, one transaction per file (so no `CREATE INDEX CONCURRENTLY`). `worker` and `grabber` wait for the expected version; any process exits if the schema is newer than it knows |
| Backup first | `app` writes an `update` backup before pending migrations on a non-empty database, and stops if it cannot (#718) |
| Expand, then contract | Add and backfill in one release; drop old columns and tables only in a later file, after no code reads them |
| Data that needs logic | Folder paths, `episode_file` grouping, secret encryption, movie versions and the TVDB remap are resumable Go jobs, not SQL. What cannot be mapped is listed for the user, never deleted or guessed. No media file is touched |
| New constraints | Fix or report offending rows before adding the constraint |
| Test | CI migrates an empty database and a populated one from the previous release (#560) |

## 3. Existing tables

| Table | Owner (module) | Verdict | Change |
|---|---|---|---|
| `schema_migrations` | `db` | Change | `checksum` |
| `user` | `auth` | Change | 5.6 |
| `session` | `auth` | Keep | Index `expires_at` (#722) |
| `settings` | `settingsapi` | Change | New `data` keys (5.1) |
| `media`, `media_season` | status calculation (`core/library`) | Change | 5.6; `status4k` dropped (API answers 1) |
| `media_request` | `httpapi` requests | Change | 5.6; `is4k`, `seasons` dropped |
| `watchlist_item`, `discover_slider` | `httpapi` | Keep | `media_type` `tv` becomes `series` |
| `blocklist` | `blocklist` | Keep | Seerr's title blocklist, not the release blocklist. `tv` becomes `series` |
| `movie_library`, `movie_file` | `core/library` | Change | 5.4 |
| `movie_collection`, `collection_movie`, `collection_tag` | `core/library` | Change | `root_folder` text becomes `root_folder_id`; dates become `DATE` |
| `series_library`, `season`, `episode` | `core/library` | Change | 5.4 |
| `tag`, `movie_tag`, `series_tag` | `core/library` | Keep | `tag` also serves indexers, proxies, applications |
| `import_exclusion` | `core/library` | Change | 5.4 |
| `quality_profile` | `models`, `core/decision` | Change | 5.3 |
| `delay_profile`, `release_profile` | `core/decision` | Change | `media_type` widens; usenet columns dropped |
| `release_blocklist` | `core/decision` | Change | 5.2 |
| `download_history` | `core/grab`, `core/importer` | Change | 5.2 |
| `media_management` | `naming`, `mediamanage` | Keep | New settings are JSON keys |
| `root_folder` | `core/library` | Change | 5.4 |
| `external_mount` | `settingsapi`, applied by the controller | Change | `mount_worker bool`; paths only below the media roots ([platform](platform.md)) |
| `indexers`, `indexer_proxies`, `indexer_history` | `indexers`, `indexerproxy` | Change | 5.5 |
| `connection` | `connect` | Change | 5.7 |
| `app_version` | `connect` | Keep | |
| `grabber_settings` | `grabber` | Change | `settings JSONB`; the Torznab key moves to `api_key` |
| `irc_definitions` | `grabber` | Change | Becomes `irc_network` and `irc_channel` |
| `irc_filters` | `grabber` | Drop | Each row becomes an `announce_filter` |
| `cross_seed_matches` | `grabber` | Drop | Replaced by `crossseed_candidate`; old rows have no download record |
| `tracker_rules` | `core/track` | Drop | Replaced by `share_limit_group`, one group per rule |

## 4. Key relations

```mermaid
erDiagram
  media ||--o{ media_season : has
  media ||--o{ media_request : has
  media_request ||--o{ media_request_season : covers
  media ||--o{ issue : has
  root_folder ||--o{ movie_library : holds
  movie_library ||--o| movie_file : has
  series_library ||--o{ season : has
  season ||--o{ episode : has
  series_library ||--o{ episode_file : has
  episode_file ||--o{ episode : delivers
  episode ||--o{ episode_numbering : "also numbered"
  movie_library |o--o{ download : target
  series_library |o--o{ download : target
  download ||--o{ download_episode : expects
  download ||--o{ download_file : plans
  download |o--o{ download_history : logs
  indexers ||--o| indexer_status : has
  artist ||--o{ album : has
  album ||--o{ album_release : has
  album_release ||--o{ track : has
  track_file ||--o{ track : delivers
  author ||--o{ book : wrote
  book ||--o{ book_edition : has
  book ||--o{ book_format : monitored
  event ||--o{ event_delivery : delivers
```

`media` (what was asked for) joins the library on media type and external id; there is no foreign key, because a
request can exist before the title and a title without a request.

## 5. New tables and changed columns

Notation: `column type`; `?` is nullable, otherwise `NOT NULL`; `FK→t (cascade|null|restrict)` gives the delete rule.
Where no type is given it is the obvious one: `id` and `*_id` `int`, `*_at` `TIMESTAMPTZ`, flags `bool`, the rest
`text`.

### 5.1 Platform (owner: [platform](platform.md) unless said)

| Table | Columns | Constraints and indexes |
|---|---|---|
| `command` | `id`, `name`, `payload jsonb`, `trigger` (scheduled, manual, event), `priority smallint`, `status` (queued, started, completed, failed, aborted, cancelled, orphaned), `exclusive_key?`, `queued_at`, `started_at?`, `ended_at?`, `duration_ms int?`, `message`, `error`, `result jsonb?`, `user_id? FK→user (null)` | index (`status`, `priority`, `queued_at`); unique (`name`, `md5(payload::text)`) where queued or started |
| `schedule` ([pipeline](download-pipeline.md)) | `name text PK`, `enabled`, `interval_minutes int?`, `cron?`, `last_run_at?`, `next_run_at?`, `last_started_at?`, `last_duration_ms int?` | not both interval and cron; every task editable |
| `event` ([pipeline](download-pipeline.md)) | `id`, `type`, `payload jsonb`, `created_at` | |
| `event_delivery` ([pipeline](download-pipeline.md)) | `event_id bigint FK (cascade)`, `consumer`, `attempts int`, `done_at?`, `next_attempt_at?`, `last_error` | PK (`event_id`, `consumer`); index `next_attempt_at` where not done |
| `log_event` | `id`, `time`, `level`, `process`, `component`, `message`, `exception` | index `time`, (`level`, `time`) |
| `health_result` | `source PK`, `level`, `message`, `wiki_url`, `first_seen_at`, `last_checked_at` | |
| `process_heartbeat` | `process PK`, `version`, `started_at`, `seen_at` | |
| `setup_token` | `hash PK`, `expires_at` | |
| `remote_path_mapping` | `id`, `host`, `remote_path`, `local_path` | unique (`host`, `remote_path`) |
| `config_version` | `section PK`, `version bigint` | rises on every write to that section; processes poll it |
| `api_key` ([api-and-urls](api-and-urls.md)) | `id`, `name`, `owner_id FK→user (cascade)`, `scope` (all, feed, radarr, sonarr, prowlarr, lidarr, readarr, bazarr, jackett, seerr, autobrr, cross-seed, qbit-manage), `indexer_ids int[]?` (feed scope), `key_hash`, `key_enc`, `is_main`, `created_at`, `last_used_at?` | unique `key_hash`; one `is_main`. A scope other than `all` or `feed` works on that application base only |
| `plugin` ([music](music.md) 3.7) | `id`, `name`, `url`, `secret` (encrypted), `manifest jsonb`, `enabled`, `last_error` | unique `name` |

`settings.data` holds general (URL base, proxy, certificate validation, allowed hosts, OIDC) and UI settings,
`requestDefaults`, `defaultQuotas`, `metadataSettings`, `network` ([requests-and-users](requests-and-users.md)) and
`notifications` with the VAPID key pair and webhooks ([notifications](notifications.md)).

### 5.2 Pipeline (owner: [download-pipeline](download-pipeline.md))

`download`, `download_episode` and `download_file` as in section 4 of that document, plus:

| Table | Add | Constraints |
|---|---|---|
| `download` | `artist_id? FK (null)`, `author_id? FK (null)`, `category` | at most one of movie, series, artist, author; none when `media_type = none`; `CHECK` on `state`, `source`, `kind`; indexes on `state` and each target |
| `download_file` | `track_ids int[]`, `book_id? FK (null)` | `CHECK` on `status`; index `download_id` |
| `download_album` | `download_id bigint FK (cascade)`, `album_id FK (cascade)` | PK both |
| `download_book` | `download_id bigint FK (cascade)`, `book_id FK (cascade)`, `format` (ebook, audiobook) | PK all three |

| Table | Columns | Constraints |
|---|---|---|
| `pending_release` | `id`, `media_type`, `movie_id?`, `series_id?`, `artist_id?`, `author_id?` (all `FK (cascade)`), `episode_ids int[]`, `album_ids int[]`, `book_ids int[]`, `book_format?`, `title`, `info_hash?`, `indexer_id? FK (null)`, `release jsonb`, `source`, `reason` (delay, client_unavailable, vpn_down), `added_at`, `release_at?` | one target; unique (`indexer_id`, `title`) |
| `download_history` add | `download_id bigint? FK (null)`, `series_id?`, `artist_id?`, `album_id?`, `author_id?`, `book_id?`, `indexer_id?` (all `FK (null)`) | `movie_id` and `episode_id` **change** from cascade to null: history is kept when a title is removed |
| `release_blocklist` add | `series_id?`, `artist_id?`, `author_id?` (`FK (cascade)`), `episode_ids int[]`, `album_ids int[]`, `book_ids int[]`, `indexer_id? FK (null)`; `movie_id` nullable | exactly one target |

### 5.3 Profiles and formats (owner: [profiles](profiles.md); music and books add theirs)

| Table | Columns | Constraints |
|---|---|---|
| `quality_profile` add | `min_format_score int`, `cutoff_format_score int`, `min_upgrade_format_score int`, `format_items jsonb` (format id, score), `language int?` (movies only), `book_format?` (ebook, audiobook; books only) | `media_type` accepts all four; unique (`media_type`, `name`) |
| `quality_definition` | `id`, `media_type`, `quality`, `title`, `min_size real?`, `preferred_size real?`, `max_size real?` | unique (`media_type`, `quality`) |
| `custom_format` | `id`, `media_type`, `name`, `include_when_renaming`, `specifications jsonb` | unique (`media_type`, `name`) |
| `delay_profile` add | `bypass_if_above_score bool`, `minimum_format_score int`; drop `enable_usenet`, `usenet_delay`, `preferred_protocol` | |

`languages` arrays hold the ids of [profiles](profiles.md) 3.8.

### 5.4 Movie and series library (owners: [movies](movies.md), [series](series.md))

| Table | Columns added or changed |
|---|---|
| `root_folder` | `media_type` (movie, series, music, book, download, other); `default_quality_profile_id?`, `default_metadata_profile_id?`, `default_monitor`, `default_tags int[]`, `calibre jsonb?` (books; secrets encrypted) |
| `movie_library` | `tmdb_id` unique again (`version` dropped); `root_folder_id FK (restrict)` replaces `root_folder`; `folder_path` unique, `NOT NULL`; add `status` (tba, announced, inCinemas, released, deleted), `sort_title`, `clean_title`, `secondary_year int?`, `website`, `ratings jsonb`, `add_options jsonb?`, `last_search_at?`; release dates `date?`; index `clean_title`. `has_file`, `file_quality`, `file_size` dropped: read from `movie_file` |
| `movie_file` | add `original_path`, `scene_name`; unique `movie_id` (Radarr: one file, with `edition`) |
| `series_library` | `tvdb_id int?` unique, `tmdb_id int?` unique (one of the two is required), `tvmaze_id int?`, `tvrage_id int?`, `imdb_id`, `title_slug` unique, `sort_title`, `clean_title`, `air_time`, `first_aired date?`, `last_aired date?`, `season_order` (every order Sonarr offers), `ratings jsonb`, `add_options jsonb?`; `root_folder_id` and `folder_path` as movies. `metadata_language` exists |
| `season` | `title`, `poster_path` |
| `episode` | `tvdb_id int?` unique, `absolute_number int?`, `scene_season int?`, `scene_episode int?`, `scene_absolute int?`, `unverified_scene_numbering`, `air_date_utc?`, `finale_type`, `last_search_at?`, `episode_file_id? FK (null)`; drop `file_path`, `file_quality`, `file_size`. `has_file` equals `episode_file_id IS NOT NULL` |
| `import_exclusion` | `id`, `media_type`, `external_id` (TMDB, TVDB, MusicBrainz or Hardcover id), `title`, `year int?`; unique (`media_type`, `external_id`) |

| New table | Columns | Constraints |
|---|---|---|
| `episode_file` | `id`, `series_id FK (cascade)`, `season_number int`, `relative_path`, `size bigint`, `date_added`, `quality`, `proper`, `real`, `languages int[]`, `release_group`, `release_hash`, `scene_name`, `release_type`, `indexer_flags int`, `media_info jsonb?` | unique (`series_id`, `relative_path`) |
| `episode_numbering` | `episode_id FK (cascade)`, `season_order`, `season_number int`, `episode_number int` | PK (`episode_id`, `season_order`). Aired numbering stays on `episode` |
| `movie_alternative_title` | `id`, `movie_id FK (cascade)`, `title`, `clean_title`, `language`, `source` (tmdb, user) | index `clean_title` |
| `series_alternative_title` | `id`, `series_id FK (cascade)`, `title`, `clean_title`, `season_number int?`, `scene_season_number int?`, `source` (tvdb, xem, user) | index `clean_title` |
| `movie_translation` | `movie_id FK (cascade)`, `language`, `title`, `overview` | PK (`movie_id`, `language`) |
| `movie_credit` | `id`, `movie_id FK (cascade)`, `person_tmdb_id int`, `name`, `kind` (cast, crew), `character`, `job`, `order int`, `image_path` | index `movie_id`, `person_tmdb_id` |
| `unmapped_file` (shared) | `id`, `media_type`, `root_folder_id FK (cascade)`, `path`, `size bigint`, `file_tags jsonb?`, `reason` | unique `path` |
| `extra_file` (shared) | `id`, `media_type`, `movie_id?`, `series_id?`, `artist_id?`, `album_id?`, `author_id?`, `book_id?`, `movie_file_id?`, `episode_file_id?`, `track_file_id?`, `book_file_id?` (all `FK (cascade)`), `relative_path`, `kind` (subtitle, metadata, image, other), `consumer`, `language`, `tags text[]` | one title; unique per title and path |
| `import_list` (shared) | `id`, `media_type`, `name`, `implementation`, `enabled`, `automatic_add`, `search_on_add`, `monitor`, `quality_profile_id FK (restrict)`, `metadata_profile_id int?`, `root_folder_id FK (restrict)`, `tags int[]`, `settings jsonb`, `last_sync_at?`, `failures int`, `disabled_until?` | unique (`media_type`, `name`) |
| `import_list_item` | `id`, `list_id FK (cascade)`, `external_id`, `imdb_id`, `title`, `year int?` | unique (`list_id`, `external_id`) |
| `auto_tag` (shared) | `id`, `media_type`, `name`, `remove_automatically`, `tags int[]`, `conditions jsonb` | unique (`media_type`, `name`) |
| `metadata_consumer` (shared) | `id`, `media_type`, `implementation`, `enabled`, `settings jsonb` | unique (`media_type`, `implementation`) |
| `custom_filter` (shared) | `id`, `page`, `user_id FK (cascade)`, `label`, `filters jsonb` | unique (`user_id`, `page`, `label`) |

### 5.5 Indexers (owner: [indexers](indexers.md))

| Table | Columns | Constraints |
|---|---|---|
| `indexers` add | `definition_id?` (no FK: a definition may disappear), `sync_profile_id FK (restrict)`, `query_limit int?`, `grab_limit int?`, `limits_unit` (day, hour), `query_timeout int?`, `redirect`, `prefer_magnet`, `pack_seed_time int?`, `vip_expires date?`, `multi_languages text[]`, `added_at`; `tags int[]`. `implementation` is cardigann, torznab, torrent_rss, torrent_potato or `native:<key>` | unique `lower(name)` (duplicates renamed `name (2)`), `protocol = 'torrent'` |
| `sync_profile` | `id`, `name`, `enable_rss`, `enable_automatic`, `enable_interactive`, `minimum_seeders int` | unique `name` |
| `indexer_proxies` | `type` adds socks4, flaresolverr; add `request_timeout int`; `tags int[]`; password encrypted | |
| `indexer_history` add | `download_id bigint? FK (null)`, `data jsonb`; event types `indexerQuery`, `indexerRss`, `indexerAuth`, `indexerInfo`, `releaseGrabbed` | index (`indexer_id`, `created_at`) |
| `indexer_status` | `indexer_id PK FK (cascade)`, `escalation_level int`, `initial_failure?`, `most_recent_failure?` (times), `disabled_till?`, `cookies` (encrypted), `user_agent`, `cookies_expire?`, `last_rss_guid`, `last_rss_date?` | |
| `indexer_definition` | `id text PK`, `source` (embedded, jackett, custom), `commit`, `supported`, `unsupported_reason`, `updated_at` | |
| `application` | `id`, `name`, `type`, `sync_level`, `settings jsonb` (encrypted), `tags int[]`, `escalation_level int`, `initial_failure?`, `most_recent_failure?`, `disabled_till?` | unique `name` |
| `application_indexer` | `application_id FK (cascade)`, `indexer_id FK (cascade)`, `remote_id int`, `last_sync_at?`, `error` | PK (`application_id`, `indexer_id`) |

### 5.6 Requests, users and issues (owner: [requests-and-users](requests-and-users.md))

| Table | Columns added or changed |
|---|---|
| `media` | `media_type` all four; movies and series: `tmdb_id int?`, `tvdb_id int?`, `imdb_id`; music and books: `foreign_type?` (artist, album, author, book), `foreign_id?` (MusicBrainz or Hardcover id); `tmdb_id` is nullable. `CHECK`: `tmdb_id` for movie and series, both foreign columns for music and book; unique (`media_type`, `tmdb_id`) and (`media_type`, `foreign_type`, `foreign_id`). Add `added_at?`, `seen_on_server_at?`, `server_item_id`, `status_override smallint?` |
| `media_season` | `seen_on_server_at?` |
| `media_request` | `quality_profile_id? FK (null)`, `root_folder_id? FK (null)`, `tags int[]`, `series_type?`, `is_auto_request`, `ignore_quota`, `failure_reason`, `monitor_option`, `album_ids text[]`, `book_ids text[]`, `book_formats text[]` (foreign ids, since the items may not be in the library yet) |
| `media_request_season` (new) | `id`, `request_id FK (cascade)`, `season_number int`, `status smallint`; unique pair; backfilled from `seasons` |
| `user` | `permissions` unchanged (Seerr's bits); `extra_permissions int` (1 Manage library, 2 request music, 4 auto-approve music, 8 request books, 16 auto-approve books); `movie_`, `tv_`, `music_`, `book_` `quota_limit int?` and `quota_days int?`; `oidc_issuer?`, `oidc_subject?` (unique pair), `jellyfin_device_id`, `avatar_version`, `watchlist_sync_movies`, `watchlist_sync_tv`, `pgp_key` |
| `override_rule` (new) | `id`, `media_type`, `users int[]`, `genres int[]`, `languages text[]`, `keywords int[]`, `quality_profile_id? FK (null)`, `root_folder_id? FK (null)`, `tags int[]` |
| `issue` (new) | `id`, `media_id FK (cascade)`, `type smallint` (1 to 4), `status smallint` (1, 2), `problem_season int`, `problem_episode int`, `created_by FK (cascade)`, `modified_by? FK (null)`, `created_at`, `updated_at`; index `media_id`, `status` |
| `issue_comment` (new) | `id`, `issue_id FK (cascade)`, `user_id FK (cascade)`, `message`, `created_at`, `updated_at` |
| `import_map` (new) | `source`, `kind`, `source_id text`, `target_id int`; PK (`source`, `kind`, `source_id`). Old ids from an imported application |

### 5.7 Notifications (owner: [notifications](notifications.md))

Every notification system shares `event` and `event_delivery`. Consumers: `connect:<id>`, `notify:<agent>[:user]`,
`grabber:<id>`, `webhook:<name>`, `subtitle:<name>`.

| Table | Columns | Constraints |
|---|---|---|
| `connection` add | `music`, `books`, `indexer` beside `movies`, `series`; secrets in `settings` encrypted | |
| `connection_status` | `connection_id PK FK (cascade)`, `initial_failure?`, `most_recent_failure?`, `escalation_level int`, `disabled_till?` | |
| `user_push_subscription` | `id`, `user_id FK (cascade)`, `endpoint`, `p256dh`, `auth`, `user_agent`, `created_at` | unique `endpoint` |
| `grabber_notification` | `id`, `name`, `type`, `enabled`, `events text[]`, `settings jsonb` | unique `name` |
| `grabber_filter_notification` | `filter_id FK→announce_filter (cascade)`, `notification_id FK (cascade)`, `events text[]` | PK both ids |
| `subtitle_notifier` | `name PK`, `enabled`, `url` (encrypted) | |

### 5.8 Grabber, cross-seed and seeding (owner: [grabber](grabber.md))

| Table | Columns | Constraints |
|---|---|---|
| `irc_network` (renamed `irc_definitions`) | keeps `id`, `name`, `enabled`, `server`, `port`, `tls`, `nick`, `invite_command`, `created_at`; `indexer_id FK (restrict)` required; add `definition_id?`, `tls_skip_verify`, `pass`, `auth_mechanism`, `auth_account`, `auth_password`, `use_bouncer`, `bouncer_addr`, `bouncer_replay`, `proxy_id? FK→indexer_proxies (null)`, `bot_mode`, `settings jsonb`, `state`, `state_since?`, `last_error`, `last_announce_at?` | rows without an indexer are disabled and listed before the constraint |
| `irc_channel` | `id`, `network_id FK (cascade)`, `name`, `password`, `announcers text[]`, `enabled` | unique (`network_id`, `name`) |
| `matrix_network` | `id`, `indexer_id FK (restrict)`, `name`, `enabled`, `homeserver`, `auth_method`, `user_id text`, `device_id text`, `token` (encrypted), `state`, `state_since?`, `last_error`, `last_announce_at?` | |
| `matrix_room` | `id`, `network_id FK (cascade)`, `room_id text`, `announcers text[]`, `enabled` | unique (`network_id`, `room_id`) |
| `announce_feed` | `id`, `name`, `type` (torznab, rss), `indexer_id FK (restrict)`, `url`, `enabled`, `interval_minutes`, `timeout int`, `max_age int?`, `categories int[]`, `cookie`, `api_key` (both encrypted), `download_type`, `max_pages int`, `process_order`, `cache_days int`, `last_run_at?`, `last_error` | unique `name` |
| `announce_feed_item` | `feed_id FK (cascade)`, `guid`, `seen_at` | PK (`feed_id`, `guid`) |
| `announce_list` | `id`, `name`, `type`, `enabled`, `source`, `url`, `api_key` (encrypted), `match_release`, `tags_included text[]`, `tags_excluded text[]`, `include_unmonitored`, `include_alternate_titles`, `include_year`, `skip_cleanup`, `filter_ids int[]`, `interval_minutes`, `last_refresh_at?`, `last_error` | unique `name` |
| `announce_filter` | `id`, `name`, `enabled`, `priority int`, `delay_seconds int`, `min_size bigint?`, `max_size bigint?`, `max_downloads int?`, `max_downloads_unit`, `max_downloads_window` (fixed, rolling), `announce_types text[]`, `wanted_only`, `duplicate_profile_id? FK (null)`, `criteria jsonb` | |
| `announce_filter_source` | `filter_id FK (cascade)`, `irc_network_id?`, `matrix_network_id?`, `feed_id?` (all `FK (cascade)`) | exactly one source; unique per filter and source |
| `announce_filter_external`, `announce_action` | `id`, `filter_id FK (cascade)`, `position int`, `type`, `enabled`, `settings jsonb` (type fields, secrets encrypted) | unique (`filter_id`, `position`). Action types: castrarium, add, outside *arr, webhook, program, watch folder, test |
| `duplicate_profile` | `id`, `name`, one `bool` per compared field ([grabber](grabber.md) 4) | unique `name` |
| `announce_release` | `id`, `irc_network_id?`, `matrix_network_id?`, `feed_id?`, `filter_id?` (all `FK (null)`), `name`, `parsed jsonb`, `download_url` (encrypted), `info_hash?`, `size bigint`, `filter_status`, `rejections text[]`, `created_at` | index `created_at` |
| `announce_action_status` | `id`, `release_id bigint FK (cascade)`, `action_id? FK (null)`, `status` (pending, grabbed, held, rejected, error), `rejections text[]`, `attempts int`, `next_attempt_at?`, `download_id bigint? FK (null)`, `updated_at` | index `release_id`, (`status`, `next_attempt_at`) |
| `release_cleanup_job` | `id`, `name`, `enabled`, `interval_minutes`, `older_than_hours int`, `statuses text[]`, `last_run_at?` | |
| `crossseed_settings` | single row, `settings jsonb` | |
| `crossseed_searchee` | `id`, `source_kind` (download, torrent_dir, data_dir, season), `download_id bigint? FK (cascade)`, `path?`, `name`, `info_hash?`, `files jsonb`, `seen_at` | unique per `download_id` or (`source_kind`, `path`, `name`) |
| `crossseed_candidate` | `id`, `searchee_id FK (cascade)`, `indexer_id FK (cascade)`, `guid`, `info_hash?`, `decision`, `first_searched_at`, `last_searched_at`, `attempts int`, `next_attempt_at?`, `download_id bigint? FK (null)` | unique (`searchee_id`, `indexer_id`, `guid`). Kept while the searchee exists, so rejections are remembered |
| `share_limit_group` | `id`, `name`, `enabled`, `priority int`, `include_all_tags`, `include_any_tags`, `exclude_all_tags`, `exclude_any_tags`, `categories` (`text[]`, qBittorrent's), `indexers int[]`, `min_torrent_size bigint?`, `max_torrent_size bigint?`, `max_ratio real`, `max_seeding_time`, `max_last_active`, `min_seeding_time`, `min_num_seeds`, `min_last_active` (`int`), `cleanup`, `share_limit_action`, `limit_upload_speed int`, `upload_speed_on_limit_reached int`, `reset_upload_speed_on_unmet_minimums`, `enable_group_upload_speed`, `group_upload_speed_exclude_stopped`, `resume_torrent_after_change`, `add_group_to_tag`, `custom_tag` | unique `name` |
| `maintenance_task` | `name PK`, `enabled` (false), `dry_run` (true), `settings jsonb` | timing lives in `schedule` |
| `maintenance_run` | `id`, `task FK (cascade)`, `dry_run`, `started_at`, `finished_at?`, `actions jsonb`, `error` | orphan reports are in `actions` |
| `recycle_item` | `id`, `original_path`, `recycled_path`, `size bigint`, `reason` (orphan, removed_torrent, deleted, replaced), `info_hash?`, `removed_at`, `delete_after?` | unique `recycled_path`. Rules: pipeline 5.4 and 5.5 |

### 5.9 Subtitles (owner: [subtitles](subtitles.md))

Subtitle actions are `command` rows; there is no second queue. "File" means exactly one of `movie_file_id`,
`episode_file_id` (`FK (cascade)`); "item" means exactly one of `movie_id`, `episode_id` (`FK (cascade)`), so
history survives a replaced video file.

| Table | Columns | Constraints |
|---|---|---|
| `subtitle_settings` | single row, `settings jsonb` (includes anti-captcha, sync, post-processing, webhooks) | secrets encrypted |
| `subtitle_profile` | `id`, `name`, `type` (basic, enhanced), `items jsonb`, `groups jsonb`, `cutoff int?`, `must_contain text[]`, `must_not_contain text[]`, `original_format`, `tag` | unique `name` |
| `movie_library`, `series_library` add | `subtitle_profile_id? FK (null)` | |
| `subtitle_provider` | `name PK`, `enabled`, `settings jsonb`, `throttled_until?`, `throttle_reason`, `failure_count int` | |
| `subtitle_file` | `id`, file, `language`, `forced`, `hi`, `path?`, `embedded_track_id int?`, `size bigint` | `path` or track; unique per file on path or track, language, forced, hi |
| `subtitle_wanted` | `id`, file, `language`, `forced`, `hi`, `first_attempt_at?`, `last_attempt_at?` | unique per file, language, forced, hi |
| `subtitle_history` | `id`, item, `action smallint`, `description`, `language`, `provider`, `score int?`, `score_out_of int?`, `subs_id`, `subtitle_path`, `video_path`, `matched text[]`, `not_matched text[]`, `upgraded_from_id? FK (null)`, `created_at` | |
| `subtitle_blocklist` | `id`, item, `provider`, `subs_id`, `language`, `created_at` | unique per item, provider, `subs_id` |
| `subtitle_search_result` | `command_id bigint PK FK→command (cascade)`, `candidates jsonb`, `expires_at` | |

Subtitle files are recorded only here. Rows of `extra_file` with `kind = subtitle` move here when this ships.

### 5.10 Music (owner: [music](music.md))

| Table | Columns and constraints |
|---|---|
| `metadata_profile` | `id`, `name` unique, `primary_types`, `secondary_types`, `release_statuses` (`text[]`) |
| `artist` | `id`, `mbid uuid` unique, `old_mbids uuid[]`, `name`, `sort_name`, `clean_name`, `disambiguation`, `type`, `status` (continuing, ended, deleted), `overview`, `overview_source`, `genres text[]`, `aliases text[]`, `links`, `images`, `ratings`, `members` (`jsonb`), `monitored`, `monitor_new_items`, `quality_profile_id FK (restrict)`, `metadata_profile_id FK (restrict)`, `root_folder_id FK (restrict)`, `path` unique, `added_at`, `last_info_sync?`, `last_search_at?` |
| `album` | `id`, `artist_id FK (cascade)`, `mbid` unique, `old_mbids`, `title`, `clean_title`, `disambiguation`, `album_type`, `secondary_types text[]`, `release_date date?`, `overview`, `genres`, `links`, `images`, `ratings`, `monitored`, `any_release_ok`, `added_at`, `last_info_sync?`, `last_search_at?` |
| `album_release` | `id`, `album_id FK (cascade)`, `mbid` unique, `title`, `status`, `duration_ms int`, `labels text[]`, `countries text[]`, `release_date date?`, `media jsonb`, `track_count int`, `monitored`; unique `album_id` where `monitored` |
| `track_file` | `id`, `album_id FK (cascade)`, `relative_path`, `size bigint`, `modified_at`, `date_added`, `quality`, `revision`, `release_group`, `scene_name`, `original_path`, `indexer_flags int`, `media_info jsonb`, `acoustid`, `tags_written_at?` |
| `track` | `id`, `album_release_id FK (cascade)`, `artist_id FK (restrict)`, `mbid`, `recording_mbid`, `medium_number int`, `track_number text`, `absolute_number int`, `title`, `duration_ms int`, `explicit`, `track_file_id? FK (null)` |
| `artist_tag` | `artist_id`, `tag_id` (`FK (cascade)`); PK both |
| `music_settings` | single row, `settings jsonb` (AcoustID and fanart.tv keys encrypted) |

### 5.11 Books (owner: [books](books.md))

Ebook and audiobook are monitored separately, so format-specific state has its own rows.

| Table | Columns and constraints |
|---|---|
| `book_metadata_profile` | `id`, `name` unique, `min_popularity real`, `skip_missing_date`, `skip_missing_isbn`, `skip_parts_and_sets`, `skip_series_secondary`, `allowed_languages text[]`, `min_pages int`, `ignored text[]` |
| `author` | `id`, `hardcover_id int` unique, `goodreads_id?`, `title_slug`, `name`, `sort_name`, `name_last_first`, `clean_name`, `aliases text[]`, `overview`, `disambiguation`, `status` (continuing, ended), `born date?`, `died date?`, `hometown`, `genres`, `links`, `images`, `ratings`, `added_at`, `last_info_sync?` |
| `author_format` | `author_id FK (cascade)`, `format` (ebook, audiobook), `monitored`, `monitor_new_items`, `quality_profile_id FK (restrict)`, `metadata_profile_id FK (restrict)`, `root_folder_id FK (restrict)`, `path`; PK (`author_id`, `format`) |
| `author_tag` | `author_id`, `tag_id` (`FK (cascade)`); PK both |
| `book` | `id`, `author_id FK (cascade)`, `hardcover_id int` unique, `goodreads_id?`, `title_slug`, `title`, `clean_title`, `release_date date?`, `genres`, `links`, `ratings`, `related_ids int[]`, `added_at`, `last_info_sync?` |
| `book_edition` | `id`, `book_id FK (cascade)`, `hardcover_id int` unique, `goodreads_id?`, `title_slug`, `format` (ebook, audiobook), `physical_format`, `isbn13`, `asin`, `title`, `language`, `overview`, `disambiguation`, `publisher`, `page_count int`, `audio_seconds int`, `release_date date?`, `images`, `ratings`, `manual_add` |
| `book_format` | `book_id FK (cascade)`, `format`, `monitored`, `edition_id? FK→book_edition (null)`, `any_edition_ok`, `last_search_at?`; PK (`book_id`, `format`) |
| `book_series` | `id`, `hardcover_id int` unique, `title`, `description`, `numbered`, `work_count int`, `primary_work_count int` |
| `book_series_link` | `series_id FK (cascade)`, `book_id FK (cascade)`, `position text`, `series_position int`, `is_primary`; PK (`series_id`, `book_id`) |
| `book_file` | `id`, `book_id FK (cascade)`, `edition_id? FK (null)`, `format`, `relative_path`, `size bigint`, `modified_at`, `date_added`, `quality`, `revision`, `release_group`, `scene_name`, `original_path`, `indexer_flags int`, `media_info jsonb`, `calibre_id int?`, `part int`, `part_count int` |
| `book_metadata_cache` | `key PK`, `value bytea`, `etag`, `fetched_at`, `expires_at`; index `expires_at` |
| `book_settings` | single row, `settings jsonb` (Hardcover token, Goodreads key and secret encrypted) |

## 6. Migration order

Steps are those of the [pipeline design](download-pipeline.md) section 8. Each row is one or more files.

| Order | With | Files add | Needs |
|---|---|---|---|
| 1 | step 0 and safety | `schema_migrations.checksum` (by the runner); `api_key`; encrypt stored secrets | backup (#718) |
| 2 | step 1 | `download` and `download_episode`, `download_file` (movie and series columns), `pending_release`, `event`, `event_delivery`, `schedule`, `command`, `log_event`, `health_result`, `process_heartbeat`, `setup_token`, `config_version`, `remote_path_mapping`; history and blocklist columns | 1 |
| 3 | before step 3 | tags to ids, unique indexer names, `indexer_id` on history, `media_type` `tv` to `series` | |
| 4 | step 3 | `root_folder_id`, series and episode identity, `episode_file` backfill, `episode_numbering`, `series_alternative_title` | 3 |
| 5 | step 4 | movie matching columns and titles, `unmapped_file`, movie versions, `quality_definition` | 4 |
| 6 | step 5 | history foreign keys to null; backfill of `download` | 2 |
| 7 | step 6 | `media` and request columns, `media_request_season`, `connection_status` | 4 |
| 8 | steps 7 to 9 | seeding, maintenance, `recycle_item`, IRC, Matrix, announce and cross-seed tables, `indexer_status` | 2 |
| 9 | with each feature | custom formats, credits; issues, quotas, permissions, override rules, push, `import_map`; import lists, extras, metadata, auto tags; definitions, sync profiles, applications, plugins; OIDC | |
| 10 | stage 5 | subtitle tables and notifiers | 4 |
| 11 | stage 6, then 7 | music tables, then book tables; their columns on shared tables, `connection` and `media` | 9 |
| 12 | contract | drop `episode.file_*`, `movie_library` file columns and `version`, `media_request.seasons`, text `root_folder`, 4K and usenet columns, old grabber tables | one release after the backfill |

Movie versions (order 5) follow [movies](movies.md) 4.2: keep the entry with the best file in its profile (ties: the
lowest version), merge tags and history onto it, remove the others. No file is moved, renamed or deleted; the extra
files are recorded in `unmapped_file`.

## 7. Where this differs from the area documents

These are consolidations; area documents follow this one for names and types.

| Topic | Area document | Here |
|---|---|---|
| Import exclusion | per-source id columns | `media_type`, `external_id` |
| Root folder on requests and override rules | path text | `root_folder_id` |
| Media type `tv` | stored | stored as `series`; `tv` only in Seerr's API |
| Filter sources | `irc_filter_network` | `announce_filter_source`, covering IRC, Matrix and feeds |

## 8. Acceptance tests

1. An empty database and a populated `0045` database migrate to the same schema.
2. Changing a merged migration file stops start-up.
3. Removing a movie or series with history leaves every history row.
4. Each target `CHECK` and unique index rejects a violating row.
5. After the `episode_file` backfill, every old `file_path` is exactly one file linked to all its episodes.
6. Two indexers with one name, and a text tag on an indexer, migrate to unique names and tag ids.
7. Deleting a tag, indexer or filter leaves no array holding its id.
8. A database dump holds no secret in clear.
9. A film with two versions migrates to one entry, and every file on disk is unchanged and listed.

## 9. Open decisions

None.
