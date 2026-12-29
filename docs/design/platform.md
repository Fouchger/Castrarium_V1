# Platform

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777)

## 1. Purpose and sources

Everything the other areas stand on: modules, processes, container control, jobs, events, Redis, security,
configuration, backups, logs, health, updates, installation and the downloaders.

| Source | Used for |
|---|---|
| Sonarr `f8e9c8e6c3` | System pages, tasks, commands, backups, events, log files, health, Settings > General and UI, sign-in methods, download client settings |
| Radarr `1652275184`, Prowlarr `3b8f0d5dff` | Extra scheduled tasks and source URLs |
| Seerr `262787e421` | CSRF, proxy, DNS cache and network settings, job schedules, caches |
| Castrarium's own | Container controller, downloaders, installer |

Upstream files read: Sonarr `Jobs/TaskManager.cs`, `Backup/BackupService.cs`, `HealthCheck/Checks/`,
`Housekeeping/Housekeepers/`, `Configuration/ConfigFileProvider.cs`, `Download/Clients/QBittorrent/`,
`Sonarr.Api.V5/{Settings,System,Logs,Health}`, `Sonarr.Http/Authentication/`,
`frontend/src/{System,Settings/General,Settings/UI}`; Radarr and Prowlarr `Jobs/TaskManager.cs` and `AppRoutes`;
Seerr `server/job/schedule.ts`, `server/lib/settings/`, `src/components/Settings/`. Today's code: `cmd/`,
`internal/`, `docker-compose*.yml`, `install.sh`.

The [target architecture](target-architecture.md) fixes the containers and the
[download pipeline](download-pipeline.md) fixes events and download states. This document does not repeat them.

## 2. Features

Status is today's code against this design.

### 2.1 System

| Upstream feature | Status | Today / what to build | Issue |
|---|---|---|---|
| Status: health list with fix links and wiki links | Partial | Four checks in `internal/httpapi/connect_health.go`, sent to Connect only; no page | #740 |
| Status: disk space table | Build | | #740 |
| Status: About (version, package version and author, runtime, database, migration, folders, mode, uptime) | Partial | `GET /api/v1/settings/about` has commit, data folder, time zone, counts, releases | #740 |
| Status: More info links | Build | Castrarium repository, wiki, issues, discussions | #740 |
| Health count badge in the sidebar | Build | | #740 |
| Scheduled tasks: interval, last run, last duration, next run, run now | Partial | `internal/jobs`, persisted in `schedule` (#571), cron schedule through the API; no editing screen, shows next run and running only | #740 |
| Command queue: queued, started, ended, duration, cancel | Build | | #740 |
| Backups: scheduled, manual, pre-update; restore; upload; download; delete | Partial | Database and `.env`: manual, weekly and pre-migration backups, restore through the API and a `restore` command (#783, `internal/backup`, `docs/backup.md`). No Backup page or upload | #718 |
| Updates: release list with changes, installed versions, install | Partial | Commit comparison and Update All on Settings > Docker | #565, #567, #740 |
| Automatic update | Build | Through the controller (3.12) | #565 |
| Events: log table with level filter, details, clear | Partial | Settings > Logs reads one JSON file | #740 |
| Log files: list, download, delete; update log files | Build | | #740 |
| Statistics page | Build | Screen in [frontend.md](frontend.md) | #740 |
| Restart and Shutdown from the header menu | Build | Through the controller (3.3) | #563 |
| Keyboard shortcuts dialog, log out | Build | [frontend.md](frontend.md) | #738 |
| "Connection lost" and "application updated" dialogs | Build | | none |
| Live screen updates, including the SignalR hub outside tools use | Build | 3.7 | none |
| `/ping` | Build | No app health endpoint | #559 |
| Housekeeping | Build | 3.8 | #722 |
| Usage analytics and error reporting | Not doing: owner decision, Castrarium sends no analytics | No screen tracking, error reporting or activity flag leaves the host (3.10) | none |
| The upstream app's own self-updater (built-in, script, apt) | Not doing | Replaced by 3.12 | |

### 2.2 Settings > General

| Upstream setting (field) | Status | Rule in Castrarium |
|---|---|---|
| Bind address (`bindAddress`) | Build | Host address the web port is published on; applied by the controller |
| Port (`port`) | Build | Published port, default 5056 from the installer; applied by the controller |
| URL base (`urlBase`) | Build | 3.17 |
| Allowed hosts (`allowedHosts`) | Build | Comma list. Other `Host` values get 400. Empty allows any and raises a health warning |
| Instance name (`instanceName`) | Partial | `applicationTitle`; also the tab title and syslog app name |
| Application URL (`applicationUrl`) | Have | Notification links, OIDC redirect |
| HTTPS (`enableSsl`, `sslPort`, `sslCertPath`, `sslKeyPath`, `sslCertPassword`) | Build | App serves TLS itself on `sslPort` (default 9898). PEM pair or PKCS#12, under `config/certs/`. A bad certificate keeps HTTP up and raises a health error |
| Open browser on start (`launchBrowser`) | Build | The installer and host `castrarium start` open the UI when a desktop session exists; no effect on a headless host |
| Authentication method (`authenticationMethod`: Forms, External, OIDC), username, password, confirmation | Partial | 3.18. Username and password are the owner's, as Seerr users |
| Authentication required (`authenticationRequired`: enabled, disabled for local addresses, disabled for localhost) | Build | 3.18 |
| OIDC (`oidcAuthority`, `oidcClientId`, `oidcClientSecret`, `oidcUserIdentifier`, `oidcScopes`, `oidcProviderName`) | Build | 3.18 |
| API key, show and regenerate (`apiKey`) | Have | #582, #592 |
| Certificate validation (`certificateValidation`: enabled, disabled for local addresses, disabled) | Build | Applies to every outbound client |
| Trusted networks (`trustedNetworks`) | Build | CIDR list of reverse proxies (#584) |
| Proxy (`proxyEnabled`, `proxyType` HTTP/SOCKS4/SOCKS5, `proxyHostname`, `proxyPort`, `proxyUsername`, `proxyPassword`, `proxyBypassFilter`, `proxyBypassLocalAddresses`) | Build | 3.19 |
| Log level (`logLevel`) | Build | info, debug, trace. Default debug. Applies to all Go containers without restart |
| Console log level (`consoleLogLevel`), console format | Build | Env; format `standard` or `clef` |
| Log size limit (`logSizeLimit`), log rotate count, log SQL, log database on/off | Build | 1 to 10 MB, default 1; 50 files; env for the last three, as upstream |
| Syslog server, port, level | Build | Env; empty server means off |
| Profiler | Build | Env; Go `pprof` on an internal port and a request timing header for Admin |
| Send analytics (`analyticsEnabled`) | Not doing: owner decision, Castrarium sends no analytics | The compatible `/api/v3/config/host` still returns it as `false` and ignores writes, so outside tools keep working |
| Update branch (`branch`) | Build | Channel: `latest` or `dev` (#567) |
| Automatic updates (`updateAutomatically`) | Build | 3.12 |
| Update mechanism and script (`updateMechanism`, `updateScriptPath`) | Not doing | Part of the upstream self-updater. The API reports mechanism `docker` |
| Backup folder, interval, retention (`backupFolder`, `backupInterval`, `backupRetention`) | Build | Defaults `appdata/backups`, 7 days (1 to 7), 28 days |
| "Show advanced" toggle | Build | Hides the fields upstream marks advanced |

Seerr network settings, on the same page:

| Seerr setting | Status | Rule |
|---|---|---|
| CSRF protection (`csrfProtection`) | Build | On by default (#583) |
| Trust proxy (`trustProxy`) | Build | On when Trusted networks is not empty |
| Force IPv4 first (`forceIpv4First`) | Build | Outbound dialler order |
| API request timeout (`apiRequestTimeout`) | Build | Shared outbound client |
| DNS cache (`dnsCacheEnabled`, force minimum and maximum TTL) | Build | In-process resolver cache, stats on the Tasks page |
| Proxy SSL (`proxySsl`) | Build | Extra proxy type "HTTPS" |
| Version check (`versionCheck`) | Partial | Turns the update check on or off |

Seerr's discovery and request settings (`locale`, `cacheImages`, `youtubeUrl`, region, hide and partial-request
switches) belong to [requests-and-users](requests-and-users.md).

### 2.3 Settings > UI

| Upstream setting (field) | Status | Values and notes |
|---|---|---|
| First day of week (`firstDayOfWeek`) | Have | Sunday, Monday |
| Week column header (`calendarWeekColumnHeader`) | Have | Four presets |
| Short date (`shortDateFormat`), long date (`longDateFormat`) | Have | Presets in `settingsapi.UISettings` |
| Time format (`timeFormat`) | Have | 12h, 24h |
| Time zone (`timeZone`) | Build | Empty means the server's `TZ` |
| Relative dates (`showRelativeDates`) | Have | |
| Theme (`theme`: auto, dark, light) | Partial | Field exists; colours in #737 |
| Header colour (`headerColor`: full colour, gradient) | Build | |
| Colour-impaired mode (`enableColorImpairedMode`) | Partial | Field exists |
| Interface language (`uiLanguage`) | Partial | Default for the install; each user's locale (Seerr) overrides it (#707) |
| Movie runtime format (Radarr) | Have | |

Every page must use these formats (#739).

### 2.4 Downloaders and containers

| Feature | Status | Issue |
|---|---|---|
| Gluetun guided settings (provider, OpenVPN, WireGuard, countries, firewall, TZ, log level) | Partial | #670, #680 |
| Gluetun server and provider options, extra variables | Build | #747 |
| Port forwarding, synced to qBittorrent | Build | #679 |
| qBittorrent container settings (PUID, PGID, TZ, ports, WebUI login) | Partial | #678, #588 |
| qBittorrent advanced preferences and categories | Have | |
| Client connection (host, port, SSL, URL base, username, password, API key), test button | Build | none |
| Category and imported category per media type; recent and older priority; initial state; sequential order; first and last piece first; content layout; tag with title tags; seed time type | Build | none |
| Completed download handling, redownload failed (also for interactive grabs), remove completed, remove failed, download client working folders | Build | #597 |
| Remote path mappings | Build | #676 |
| Start, stop, restart, pull, status, logs per container | Partial | #564, #666 |
| Update All | Partial | #563, #564, #565 |
| Docker Hub sign-in (password and device code) | Have | #677 |
| External folders and host browser | Partial | #676, #666 |
| Controller with fixed actions | Build | #557 |

## 3. Behaviour

### 3.1 Modules

| Package | Holds | Used by | Change |
|---|---|---|---|
| `cmd/server`, `cmd/worker`, `cmd/grabber`, `cmd/controller`, `cmd/scripts` | Wiring only | | Jobs and loops leave `cmd/server` (#735) |
| `internal/config` | Environment | all | Validate; fail fast with the variable name |
| `internal/db` | Pool, migrations, queries | app, worker, grabber | #724 |
| `internal/secrets` | Encrypt and decrypt stored secrets | app, worker, grabber | New |
| `internal/outbound` | The one HTTP client and dialler: proxy, certificates, DNS cache, timeout | all that call out | New |
| `internal/core/sched` | Schedule, command queue, runner | app (enqueues), worker | Replaces `internal/jobs`, `internal/jobqueue` |
| `internal/core/events` | Outbox and delivery ([pipeline](download-pipeline.md) section 6) | all write, worker delivers | #761 |
| `internal/applog` | Logging, files, event table, syslog | all | |
| `internal/health` | Checks and results | worker runs, app reads | New, from `connect_health.go` |
| `internal/backup` | Dump, archive, retention, restore | worker, app (restore, pre-migration) | #718 |
| `internal/auth`, `internal/ratelimit`, `internal/redact` | Security | app | |
| `internal/controller` | Container spec, validation, Docker actions | controller only | From `internal/dockerctl` |
| `internal/controllerclient` | Typed calls to the controller | app, worker | New |
| `internal/cache` | Named caches with stats | app, worker | |

An import test fails if anything but `cmd/controller` imports `internal/controller`.

### 3.2 Processes and networks

| | app | worker | grabber | controller |
|---|---|---|---|---|
| Listens on | 5055, `sslPort` | 7071, internal, `/health` | 7070 | 7072, internal |
| Runs migrations | Yes, the only one | No, waits for the expected version | No, waits | No database |
| Scheduler and commands | Enqueues | Runs worker jobs and commands | Runs its own jobs and the commands marked for it ([grabber](grabber.md) 7) | None |
| Docker API | None | None | None | Through the socket proxy |
| Mounts | media roots, `config/secret.key` and its own token (writes `config/certs`, and the key on rotation and restore), `appdata/logs`, `appdata/backups`, `appdata/scripts` (read-only) | media roots, `config/secret.key` and its own token (read-only), `appdata/logs`, `appdata/backups`, `appdata/qbittorrent` (read-only) | `config/secret.key` and its own token (read-only), `appdata/logs`, `/data` (read-only) and the watch folders of filter actions | `config`, `appdata`, install folder |
| Health | `/ping`: 200 `{"status":"OK"}` when database reachable and frontend up | `/health`: database and scheduler tick under 2 minutes | `/health` | `/health` |

| Network | Members |
|---|---|
| `edge` | app (published ports) |
| `backend` | app, worker, grabber, postgres, redis |
| `vpn` | app, worker, gluetun (and so qBittorrent) |
| `control` (internal) | app, worker, controller |
| `socket` (internal) | controller, socket proxy |
| `solver` | app, worker, cfsolver |
| `subtitles` | worker, subtitles |
| `scripts` (internal) | app, worker, grabber, scripts |
| `scripts-out` | scripts (its own way out) |

The grabber also has its own outbound network for IRC. It is not on `vpn`, so it cannot reach qBittorrent.

Start order: controller, postgres and redis healthy → app (backup if migrations pending, migrate, serve) →
worker and grabber. Each Go process exits non-zero if the schema is newer than it knows.

Shutdown on SIGTERM (#563): stop taking work, give running requests and commands 30 s, then mark unfinished
commands `orphaned`; `stop_grace_period: 40s`. The app supervises the Next.js child and exits if it dies (#559).

One worker: it holds a PostgreSQL advisory lock while running; a second one waits.

**User programs.** Custom scripts, the import script, Program actions and external program filters run only in
`castrarium-scripts`, never in app, worker or grabber, which hold `secret.key`, tokens and database passwords. It
mounts the media roots (the download root read-only), `appdata/scripts` (read-only) and nothing else: no `config`, no
database or Redis network, no Docker. A caller sends the script, arguments and variables with its own token and gets
the exit code and output. Scripts reach Castrarium's API with a key the owner gives them, as they would reach
Sonarr's.

### 3.3 Container controller

`castrarium-controller` is the only container that talks to the socket proxy. It holds the container
specification inside its own image, and callers can only choose from it.

| Rule | Detail |
|---|---|
| Services | app, worker, grabber, scripts, cfsolver, subtitles, postgres, redis, gluetun, qbittorrent, socket-proxy, controller |
| Caller | Bearer token per caller, generated at install, in `config/`. `control` network only |
| Never accepted | Image name, command, capability, device, privilege, network, or a free mount path |
| Accepted parameters | Channel or version (`latest`, `dev`, `vX.Y.Z`), published ports and bind address, PUID/PGID/UMASK/TZ, typed Gluetun and qBittorrent settings, external folders |
| External folders | A name and a path **below a media root**. Roots are set on the host (`CASTRARIUM_MEDIA_ROOTS`, default `/mnt:/srv:/media`) and no caller can change them. Symlinks are resolved first, the resolved path is what gets mounted, and it is resolved and checked again at every container create (a changed result refuses the create); a root itself inside `/etc`, `/proc`, `/sys`, `/dev`, `/root`, `/var/run` or `/var/lib/docker` is refused |
| Env files | The controller writes one env file per service, mode 600, `$` escaped, so each gets only its own values (#670, #677) |
| Locking | One operation at a time; a second gets 409 with the running one's id |
| Safety | Renders and validates the whole compose file before touching anything (#564) |
| Records | Every operation: caller, user, parameters without secrets, result, output in `appdata/logs/update/` |
| Gluetun restarts | Watches Docker events; whenever Gluetun starts, restarts qBittorrent after Gluetun is healthy |
| Self-update | Updates every other service first, then starts a one-shot helper from the fixed specification which replaces the controller |

| Route (port 7072) | app | worker |
|---|---|---|
| `GET /v1/services`, `GET /v1/services/{name}`, `GET /v1/services/{name}/logs?tail=` | Yes | Yes |
| `POST /v1/services/{name}/{start,stop,restart,pull,recreate}` | Yes | qbittorrent and gluetun only |
| `PUT /v1/services/{gluetun,qbittorrent}/settings`, `PUT /v1/services/qbittorrent/categories` | Yes | No |
| `PUT /v1/stack/network`, `PUT /v1/stack/folders`, `GET /v1/folders/browse?path=` | Yes | No |
| `POST /v1/stack/{update,restart,shutdown}` | Yes | `update` only |
| `POST /v1/registry/login`, `POST /v1/registry/device-login` | Yes | No |
| `GET /v1/operations/{id}` | Yes | Yes |

Restart restarts app, worker, grabber, cfsolver and subtitles. Shutdown stops every Castrarium and downloader
container except the controller and socket proxy; `castrarium start` on the host brings them back.

This closes #557: a compromised app can only ask for the listed actions.

### 3.4 Commands and scheduler

A **command** is one run of one task, from the schedule, a button or an event.

| Rule | Detail |
|---|---|
| Storage | `command` table (section 4). Redis only wakes the worker. No queue is kept outside Postgres |
| States | `queued` → `started` → `completed` / `failed` / `aborted` / `cancelled`; `orphaned` when the worker died |
| Claim | `FOR UPDATE SKIP LOCKED`, by priority then `queued_at`. Each command names its process, `worker` or `grabber`, which alone claims it |
| De-duplication | Same name and payload already `queued` or `started` returns that one |
| Exclusivity | Commands sharing an `exclusive_key` (`disk`, `backup`, `rss`) do not run together |
| Concurrency | 3 general slots plus 1 reserved for high priority |
| Recovery | At start, `started` rows become `orphaned`; scheduled ones are queued again |
| Cancel | Queued commands, and started ones between items |
| History | Finished rows kept 1 day, failed 7 days |

The scheduler ticks every 30 s. Each task has an interval or a cron expression, both editable on System > Tasks,
with "Reset to default" and a minimum of 1 minute (each RSS sync 10 minutes, 0 off; `Backup` 1 to 7 days). Overdue
tasks after a restart run within 2 minutes with up to 60 s of jitter (#571). A first install sets
`last_run_at = now`.

### 3.5 Scheduled tasks

The download tracking loop (30 to 60 s) is a loop inside the worker, shown on the Tasks page but not queued.
There is no periodic "search all missing"; upstream relies on RSS. The "Search missing" buttons stay.

| Task (`name`) | Default | From | Today | Rules in |
|---|---|---|---|---|
| `RefreshMonitoredDownloads` | 1 min | Sonarr, Radarr | 2 jobs, 2 min | download-pipeline |
| `RssSyncMovies` | 30 min | Radarr | none (#598) | download-pipeline |
| `RssSyncSeries` | 15 min | Sonarr | none (#598) | download-pipeline |
| `RssSyncMusic` | 15 min | Lidarr | none | download-pipeline, music |
| `RssSyncBooks` | 15 min | Readarr | none | download-pipeline, books |
| `ImportListSync` | 5 min | Sonarr, Radarr | none (#743) | movies, series |
| `RefreshSeries` | 12 h | Sonarr | 12 h | series |
| `UpdateSceneMapping` | 3 h | Sonarr | none | series |
| `RefreshMovies` | 24 h | Radarr | 24 h | movies |
| `RefreshCollections` | 24 h | Radarr | 24 h | movies |
| `DiskScan` | 24 h | ours | movie disk scan | movies, series |
| `PlexRecentScan`, `JellyfinRecentScan`, `EmbyRecentScan` | 5 min | Seerr | none | requests-and-users |
| `PlexFullScan`, `JellyfinFullScan`, `EmbyFullScan` | 03:00 daily | Seerr | Plex 6 h; others never (#690) | requests-and-users |
| `AvailabilitySync` | 05:00 daily | Seerr | none (#685) | requests-and-users |
| `PlexWatchlistSync` | 3 min | Seerr | none (#696) | requests-and-users |
| `PlexTokenRefresh` | 05:00 daily | Seerr | none | requests-and-users |
| `BlocklistedTags` | 01:30 every 7th day | Seerr | on save only (#699) | requests-and-users |
| `ImageCacheCleanup` | 05:00 daily | Seerr | none | requests-and-users |
| `IndexerDefinitionUpdate` | 24 h | Prowlarr | none | indexers |
| `ApplicationIndexerSync` | 6 h | Prowlarr | none | indexers |
| `IndexerHistoryCleanup` | 24 h | Prowlarr | none (#722) | indexers |
| `SeedingRules` | 5 min | qbit_manage | Grabber share limits | grabber |
| `VpnCheck` | 1 min | ours | none | 3.14 |
| `CheckHealth` | 6 h, and on events | Sonarr | 15 min | 3.11 |
| `ApplicationUpdateCheck` | 6 h | Sonarr | on page load | 3.12 |
| `Housekeeping` | 24 h | Sonarr | none | 3.8 |
| `CleanUpRecycleBin` | 24 h | Sonarr | 24 h | download-pipeline |
| `Backup` | 7 days | Sonarr | 7 days (#783) | 3.9 |
| `MessagingCleanup`, `ClearExpiredCache` | 5 min | Sonarr | in-memory sweep | |

RSS sync is scheduled per library. The interval (`rssSyncInterval`, minimum 10, 0 off) is edited under Settings >
Indexers options or System > Tasks; both change the same value. Libraries due at the same scheduler tick run as
one `RssSync` command, so each indexer's feed is fetched once and the results are offered to all of them. The
toolbar's RSS sync button, and the `RssSync` command on a source application's API base, run that library only.

Seerr's `radarr-scan`, `sonarr-scan`, `download-sync` and `download-sync-reset` kept a second application in
step. The shared library does that at once, so they are not tasks; the Seerr jobs API lists their ids and
running one triggers `AvailabilitySync`. Subtitles, music and books list their tasks in their own documents and
use this scheduler.

### 3.6 Events between processes

The `event` and `event_delivery` tables in the [pipeline design](download-pipeline.md) are how one process tells
another that something happened.

| Event | Raised by | Consumers |
|---|---|---|
| `health.issue`, `health.restored` | worker | notifications and Connect |
| `application.updated` | app at start | notifications and Connect |
| `backup.failed`, `vpn.down`, `vpn.restored` | worker | health, notifications |

Delivery is at least once, so consumers are idempotent. Backoff 10 s, 1 min, 5 min, 30 min, then hourly; after
24 attempts it stops and raises a health warning. Delivered events are deleted after 7 days.

Reload signals (settings, indexers, IRC, #570) are not events: each save raises a version number in Postgres,
every process reads it every 30 s, and Redis only makes that sooner.

### 3.7 Redis and live updates

| Use | Key or channel | If Redis is lost or down |
|---|---|---|
| Wake worker | pub/sub `castrarium:wake` | Worker polls every 5 s |
| Settings reload | pub/sub `castrarium:config` | 30 s poll |
| Screen updates | pub/sub `castrarium:ui` | Screens refresh on their timers |
| Rate limits | `rl:<scope>:<key>` with TTL | Fall back to in-memory limits |
| Shared cache | `cache:<name>:<key>` with TTL; never a secret | Cache miss |

Nothing else goes in Redis.

The browser subscribes to server-sent events at `GET /api/v1/events/stream`:
`{ "resource": "queue", "action": "updated", "id": 12 }`, then refetches. Messages are filtered by the user's
permissions. The same messages feed the SignalR hub at `/signalr/messages` and each application base
(`/sonarr/signalr/messages`, `/radarr/...`), with upstream resource names and payloads
([api-and-urls](api-and-urls.md)).

### 3.8 Housekeeping

| Removes | Age |
|---|---|
| Expired sessions and reset tokens | on expiry (#722) |
| `log_event` | 7 days |
| `command` | 1 day, failed 7 days |
| Delivered `event` rows | 7 days |
| Indexer history | 30 days, setting |
| Orphaned library rows, extra-file records, blocklist, pending releases, remote path mappings | when the parent is gone |
| Unused tags, orphaned media covers, temporary backup and update files | each run |
| Timestamps set in the future | clamped to now |

It never deletes a media file, `history` or `request` rows.

### 3.9 Backups and restore

| Item | Rule |
|---|---|
| File | `castrarium_backup_v<version>_<yyyy.MM.dd_HH.mm.ss>.zip` |
| Contents | `manifest.json` (version, schema version, PostgreSQL major, type, key id, SHA-256 per file), `database.dump` (`pg_dump -Fc`), `config/stack.json` (controller parameters without secrets), certificates, qBittorrent `qBittorrent.conf` and `categories.json`, `secret.key.enc` when a backup password is set |
| Not included | Media, torrents and `.fastresume` data, logs, image cache, Redis, the plain secret key, env files (rebuilt from the database) |
| Folders | `scheduled/`, `manual/`, `update/` under the backup folder |
| Retention | Scheduled and update older than the retention are removed; manual never automatically; the newest scheduled one is always kept |
| Who | Scheduled and manual: worker. Before migrations: app at start-up, and it stops if the backup fails. Before an update: whoever starts it (app, or worker for an automatic update), before calling the controller |
| Client | Images ship a `pg_dump` matching the bundled PostgreSQL major |
| Protection | File mode 600; download needs Admin and is logged |

**Secrets and the backup password.** Secrets in the database are encrypted with `config/secret.key`, which is
not in backups. Setting a backup password wraps that key with an Argon2id-derived key and stores the result as
`config/secret.key.enc`; every later backup copies it, so the password itself is never stored. Without a
password, a backup restored onto a new machine needs the old key file, or every secret must be typed again. The
setup wizard and the Backups page say so and ask for a password until one is set or declined.

Restore (list or upload, Admin, typed confirmation):

1. Check the zip, hashes and manifest. Refuse a newer schema or a different product.
2. If the key id differs, ask for the backup password. With none, list the secrets that will be blank and
   require confirmation.
3. Take a `manual` safety backup.
4. Maintenance mode: API answers 503 except status; worker and grabber finish and pause.
5. Load the dump into a new database. Only when that succeeds, swap names; keep the old one until next start.
6. Put back the config files, keeping this host's folders and database password.
7. Restart through the controller. Migrations run forward.
8. Removal and import stay paused until one disk scan and one tracking pass finish.

Into an empty stack: `install.sh --restore <zip>`.

### 3.10 Logs and events

| Output | Content | Rule |
|---|---|---|
| Console | All, at console level and format | `docker logs` |
| Files `appdata/logs/castrarium.<process>[.debug\|.trace].txt` | By level | Rotate at the size limit, keep 50. One writer per file |
| `log_event` table | Info and above | Behind System > Events |
| Syslog | At syslog level | When a server is set |
| `appdata/logs/update/` | Controller operations and installer output | Survives restarts (#564) |

Every entry: time, level (`trace`, `debug`, `info`, `warn`, `error`, `fatal`), process, component, message,
exception. `redact` runs before any output, for URLs, API keys, passkeys, cookies, tokens and passwords (#587).
Failed sign-ins, user and permission changes, settings changes, container actions, backup download and restore
are logged at info with user and client address (#585).

No analytics (owner decision): Castrarium has no analytics or error-reporting client and no setting for one. Errors stay in the
outputs above. The update check sends no flag saying whether the installation is in use.

### 3.11 Health

Results are stored in `health_result`. Checks run at start, every 6 h, on the related event (debounced 5 s) and
on demand. For 15 minutes after start, results show on screen but send no notification.

| Check | Level | Fails when |
|---|---|---|
| `RootFolderCheck` | Error, Warning | A root folder is missing, or empty when it should not be |
| `MountCheck` | Error | A library mount is read-only |
| `HardlinkCheck` (ours) | Warning | Download and library folders are on different filesystems (#676) |
| `DiskSpaceCheck` (ours) | Warning, Error | Under 5 GB, under 1 GB on data or appdata |
| `RecyclingBinCheck` | Error | Bin not writable |
| `AppDataLocationCheck` | Warning | Database or appdata inside a container layer |
| `FolderMountCheck` (ours) | Error | Containers see different data at the same path (#666) |
| `DownloadClientCheck` | Error, Warning | qBittorrent not configured or not reachable |
| `DownloadClientStatusCheck` | Error, Warning | Client backed off after repeated failures |
| `DownloadClientRootFolderCheck` | Warning | Download folder inside a root folder |
| `DownloadClientRemovesCompletedDownloadsCheck` | Warning | Share action removes files |
| `RemotePathMappingCheck` | Error | A reported path does not exist here |
| `ImportMechanismCheck` | Warning | Completed download handling off |
| `VpnCheck` (ours) | Error | Tunnel not confirmed, or the Gluetun firewall is off |
| `IndexerRssCheck`, `IndexerSearchCheck` | Error, Warning | No indexer enabled or available |
| `IndexerStatusCheck`, `IndexerLongTermStatusCheck` | Warning, Error | Indexers backed off; over 6 h |
| `IndexerJackettAllCheck` | Warning | A Torznab indexer points at Jackett's "all" endpoint |
| `ImportListStatusCheck`, `ImportListRootFolderCheck` | Warning, Error | Lists failing; their root missing |
| `NotificationStatusCheck` | Warning, Error | Connections failing |
| `ProxyCheck` | Error | Outbound proxy cannot be resolved or used |
| `RemovedSeriesCheck`, and the same for movies | Error | Title gone from the metadata source |
| `ApiKeyValidationCheck` | Warning | API key under 20 characters |
| `AllowedHostsCheck` | Warning | Allowed hosts empty |
| `OidcConfigurationCheck` | Error | OIDC chosen but not configured, authority not HTTPS, or discovery fails |
| `PasswordResetTokenCheck` | Notice, Warning | A reset token is set in the environment; too short |
| `PackageGlobalMessageCheck` | Notice, Warning, Error | `CASTRARIUM_PACKAGE_MESSAGE` set by whoever packaged it |
| `SystemTimeCheck` | Error | Clock off by more than a day |
| `UpdateCheck` | Warning, Error | Update available, or containers differ in build |
| `WorkerCheck`, `ControllerCheck`, `SolverCheck`, `ScriptsCheck` (ours) | Error | No heartbeat or no answer for 2 minutes |
| `BackupCheck` (ours) | Warning | Last scheduled backup failed |

Upstream checks not built: `DownloadClientSortingCheck` (Usenet client sorting) and `IndexerDownloadClientCheck`
(indexer tied to a second client).

### 3.12 Updates

- Releases are tagged `vX.Y.Z`; all Castrarium images carry the same tag (#566, #567). Third-party images are
  pinned in the controller's specification.
- System > Updates lists GitHub releases for the channel, marks installed versions, and offers **Install
  latest**. A major version needs a second confirmation.
- Install: app takes an `update` backup → controller pulls everything → renders and validates → recreates
  changed services, app near last, itself last → the app shows the result after restart (#564, #565).
- A failed pull changes nothing. A service that is not healthy within 5 minutes puts the previous images back;
  if migrations ran, the `update` backup is restored too.
- **Automatic updates** (off by default): after `ApplicationUpdateCheck`, the worker starts the same install
  when no download is importing and no command is running. Major versions are never automatic.
- A PostgreSQL major change is dump, new data folder, restore, keeping the old folder. If that cannot be done the
  update is refused before anything is replaced. `install.sh` does this today through `scripts/upgrade-postgres.sh`
  (#788); the in-app update does not yet replace the compose file.

### 3.13 Installation and configuration

`install.sh` is the one-line install and upgrade.

| Step | Detail |
|---|---|
| Preflight | root, amd64 or arm64 (#568), Docker and Compose versions, free space, ports, `/dev/net/tun` |
| Old data | Detect the PostgreSQL 18 layout or the old named volume and convert by dump and restore, or stop with instructions (#717) |
| Users | `PUID`, `PGID`, `UMASK`, `TZ` from the invoking user; create and own `data/`, `appdata/*`, `config/` (#558) |
| Secrets | On first install only: database and Redis passwords, `secret.key`, controller and Gluetun tokens (#569) |
| Folders | `data/{downloads,movies,tv,music,books}` on one filesystem so hardlinks work (#676); ask for extra media roots |
| Compose file | Rendered by the controller image from its specification |
| First user | Print a one-time setup token; setup requires it (#586) |
| Re-run | Keeps version channel, ports, config and folders |
| Host command | `castrarium start`, `stop`, `status`, `restore <zip>`, `add-root <path>` |

| Layer | Holds | Changed by |
|---|---|---|
| Environment (install `.env`) | Database, Redis, media roots, PUID/PGID, TZ, developer options | Installer, hand |
| `config/` | `secret.key`, one token folder per service, certificates, `stack.json`; each container mounts only what 3.2 lists | Installer, controller |
| Settings in Postgres | Everything on the Settings and Downloaders screens | API |
| Area tables | Profiles, indexers, connections, root folders | Their screens |

Environment wins and the screen shows the field as locked. Every general setting can also be set as
`CASTRARIUM__<SECTION>__<KEY>`, as Sonarr allows. Read today: `PORT`, `DB_*`, `REDIS_ADDR`, `API_KEY`,
`OMDB_API_KEY`, `CFSOLVER_URL`, `COMPOSE_PROJECT_DIR`, `COMPOSE_PROJECT_NAME`, `CASTRARIUM_HOST_DIR`,
`NEXT_DEV_URL`, `TZ`; the three `COMPOSE_*` and host folder variables move to the controller.

### 3.14 VPN

| Rule | Detail |
|---|---|
| Check | Worker and app ask Gluetun's control server with their own token. Healthy means VPN running and a public IP that is not the host's |
| Before any add | Fails closed: the release becomes pending ([pipeline](download-pipeline.md)) |
| Tunnel lost | `VpnCheck` pauses all torrents, records which, raises `vpn.down`; resumes only those on `vpn.restored` |
| Kill switch | Turning the Gluetun firewall off needs typed confirmation and stays a health error (#680) |
| Gluetun restarts | The controller restarts qBittorrent (3.3) |
| Port forwarding | Setting on the Gluetun page; worker reads the port and writes it to qBittorrent's listen port (#679) |

### 3.15 qBittorrent

| Rule | Detail |
|---|---|
| Default | The bundled container; connection fields filled in by the installer |
| Container settings | Typed settings go to the controller, which writes env and `qBittorrent.conf` with the container stopped |
| Runtime preferences | Through the WebUI API |
| qBittorrent's own screens (`/webui/*`) | Admins get them through a filter which refuses what would break [pipeline](download-pipeline.md) invariants: adding torrents, removing with files, moving or renaming data, automatic torrent management, share actions that remove, and the save-path and run-program preferences. Each refusal says where Castrarium does it. Everything else passes |
| Published WebUI port | Off by default. The owner may publish it on the host for outside tools; the screen says this bypasses the filter and the guards (today it is published on `127.0.0.1`) |
| Category changes | Imported category, queue "change category" and category rules never move data: automatic torrent management is switched off for the torrent first, except where [pipeline](download-pipeline.md) invariant 1 allows a move |
| Ports | A change updates the published mapping, the client connection and the env file together (#678) |
| Client settings | As section 2.4, per media type for category and priority. Completed download handling and failed handling drive the [pipeline](download-pipeline.md) |
| Remote path mappings | `host`, `remote_path`, `local_path`; applied to every path the client reports; longest prefix wins |
| Always behind Gluetun (owner decision) | The only client is the bundled container, on Gluetun's network. Its host and port inside the stack are fixed: no screen, API (including `/api/v3/downloadclient` and its siblings), import from another application or restored backup can point Castrarium at another qBittorrent, and the controller creates qBittorrent with no other network |
| Secrets | Stored encrypted; never returned by the API |

Source URL `/settings/downloadclients` opens this page.

### 3.16 Security

Sign-in methods are in 3.18; permissions and quotas are in [requests-and-users](requests-and-users.md).

| Control | Rule | Issue |
|---|---|---|
| Session | HttpOnly, SameSite=Lax, Secure over HTTPS; renewed at most daily; absolute maximum 90 days | #722 |
| API key | `X-Api-Key`, or `apikey` query where the source URL uses it; constant-time compare; bad `X-API-User` is 403 | #592 |
| CSRF | Cookie requests with unsafe methods need matching `Origin` or `Referer` | #583 |
| Rate limits | Sign-in, reset, setup: per client address and per account, bounded memory | #577, #584 |
| Secrets at rest | AES-256-GCM, stored as `enc:v1:<key id>:<data>`. Covers passwords of other systems, API keys, tokens, cookies, passkeys, VPN keys. `castrarium rotate-key` re-encrypts | #582 |
| Secrets in responses | Masked (`********`); saving the mask keeps the value | #582 |
| Headers | `frame-ancestors 'self'`, `nosniff`, `same-origin` referrer, CSP | #591 |
| Every route | Declares its permission; a test lists routes without one | #589 |
| Containers | Non-root app, worker, grabber, cfsolver, controller; networks as 3.2 | #558, #569 |
| Database and Redis | Generated passwords, no published ports | #569 |

### 3.17 URL base

One value, for example `/castrarium`. Every page, asset, API, feed, hub and source-application base is served
under it, and generated links and redirects include it. `/ping` answers with and without it. The frontend is
built with a placeholder path that the app replaces with the configured value when it starts, so a change needs a
restart (the screen says so). Cookies are scoped to the base.

### 3.18 Sign-in methods

| Setting | Behaviour |
|---|---|
| Forms (default) | Castrarium, Plex, Jellyfin and Emby accounts ([requests-and-users](requests-and-users.md)) |
| OIDC | Authorisation code with PKCE. `GET /login/sso`, callback `/signin-oidc`, `/logout`, `POST /logout/backchannel`. Scopes default `openid profile email`; button shows the provider name. The identity matching `oidcUserIdentifier` signs in as the owner; others sign in only if linked on their profile. Claim mapping is ported from `Sonarr.Http/Authentication/AuthenticationBuilderExtensions.cs` |
| External | A reverse proxy has already authenticated. Accepted only from trusted networks: the user named in a configured header, or the owner when no header is set |
| Required: disabled for local addresses / localhost | Requests from those addresses act as the owner. CGNAT counts as local only with the env switch, as upstream. Confirmation and a permanent warning on the Security section |

`Basic` sent by an API client is treated as Forms. Owner recovery: `POST /reset-password/request` writes a
one-time token to the log (one request per address at a time), or the token is set in the environment.

### 3.19 Outbound proxy and certificates

Every outbound call goes through `internal/outbound`: metadata, indexers, solver targets, notifications, lists,
updates, media servers. The bypass filter (comma list with `*` wildcards) and "bypass local addresses" are
honoured. An indexer's own proxy overrides the global one. Calls between Castrarium containers and to the bundled
qBittorrent never use it. Certificate validation follows the setting; "disabled for local addresses" covers
private, loopback and link-local ranges.

## 4. Data

Column types belong in [data-model.md](data-model.md).

| Table | Columns | Note |
|---|---|---|
| `command` | id, process (worker, grabber), name, payload jsonb, trigger (`scheduled`, `manual`, `event`), priority, status, exclusive_key, queued_at, started_at, ended_at, duration_ms, message, error, user_id | Index on (status, priority, queued_at) |
| `schedule` | name, last_run_at, next_run_at (agreed) + interval_minutes, cron, last_started_at, last_duration_ms | Interval or cron, not both |
| `log_event` | id, time, level, process, component, message, exception | Index on time, level |
| `health_result` | source, level, message, wiki_url, first_seen_at, last_checked_at | Primary key (source) |
| `process_heartbeat` | process, version, started_at, seen_at | Every 30 s |
| `setup_token` | hash, expires_at | Removed once the owner exists |
| `remote_path_mapping` | id, host, remote_path, local_path | |
| `config_version` | section, version | Reload signal |

API keys (`api_key`) are defined in [api-and-urls](api-and-urls.md), section 2.1.

Backups are read from the folder, not a table. `schema_migrations` has `checksum` (#779): unique numbers checked
in CI, existing names kept, advisory lock while migrating. Controller operations are files, since the controller
has no database.

## 5. API

Conventions and source-compatible paths, including `/sonarr/api/v3/system/...` and the other application bases,
are in [api-and-urls.md](api-and-urls.md); those are adapters onto these. All need Admin unless noted.

| Method and route (`/api/v1`) | Does |
|---|---|
| `GET /ping` (no prefix, public) | Liveness |
| `GET /status` (public) | Version and update flag |
| `GET /system/status` | About fields |
| `POST /system/restart`, `POST /system/shutdown` | Through the controller |
| `GET /health`, `POST /health/check` | Results; run now |
| `GET /diskspace` | path, label, freeSpace, totalSpace |
| `GET /system/task`, `PUT /system/task/{name}` | Schedule; edit interval or cron |
| `GET /command`, `POST /command {name,…}`, `DELETE /command/{id}` | Queue; start (201); cancel |
| `GET /system/backup` | List. Make one with `POST /command {"name":"Backup"}` |
| `GET /system/backup/{id}/download`, `DELETE /system/backup/{id}` | |
| `POST /system/backup/restore/{id}`, `POST /system/backup/restore/upload` | Restore |
| `PUT /system/backup/password` | Set or clear the backup password |
| `GET /update`, `POST /update/install` | Releases; install |
| `GET /log?page&pageSize&sortKey&level`, `DELETE /log` | Events |
| `GET /log/file`, `GET /log/file/{name}.txt`, `DELETE /log/file`, same under `/log/file/update` | Files; name must match the listed set |
| `GET /events/stream` (signed in) | Live updates |
| `GET`, `PUT /settings/general`; `GET`, `PUT /settings/ui` | Section 2 |
| `GET`, `PUT /downloaders/{gluetun,qbittorrent}`, `POST /downloaders/qbittorrent/test` | Settings |
| `GET`, `POST /downloaders/remotepathmapping`, `PUT`, `DELETE .../{id}` | |
| `GET /containers`, `POST /containers/{name}/{action}`, `GET /containers/{name}/logs` | Through the controller |

Today's `/settings/{about,logs,jobs,cache,main,ui,gluetun,qbittorrent,dockerhub}` routes stay as aliases.

## 6. Screens

All inside the [shell](frontend.md).

| Page | Content | Actions |
|---|---|---|
| `/system/status` | Health (message, level, fix link), disk space, About, More info | Re-check |
| `/system/tasks` | Scheduled (name, interval, last run, last duration, next run); Queue (name, queued, started, ended, duration); Caches (hits, misses, keys) | Run, edit schedule, cancel, flush |
| `/system/backups` | Name, type, size, time | Back up now, restore (row or upload), download, delete, set password |
| `/system/updates` | Releases with New and Fixed, installed markers | Install latest |
| `/system/events` | Level, time, component, message; detail dialog | Refresh, clear, filter All/Info/Warn/Error, choose columns |
| `/system/logs/files`, `/system/logs/files/update` | File name, last write, download | Refresh, clear |
| `/settings/general` | Host, Security, Proxy, Logging, Updates, Backups | Save, show advanced, reset API key (confirm), restart-required banner |
| `/settings/ui` | Calendar, Dates, Style, Language | Save |
| `/downloaders/gluetun` | Settings, status, public IP, forwarded port, logs | Save, start, stop, restart, pull |
| `/downloaders/qbittorrent` | Container, connection, client behaviour, preferences, categories, remote path mappings, logs | Save, test, start, stop, restart, pull |
| `/downloaders/containers` | Every container: state, health, image, build; Docker Hub sign-in; current operation | Actions, Update All |
| `/downloaders/grabber` | [grabber.md](grabber.md) | |
| External folders (in `/settings/mediamanagement`) | Media roots, mapped folders, which containers see each | Browse, add, edit, remove |

Source URLs that must redirect: `/system/backup` (Radarr, Prowlarr, Lidarr, Readarr) → `/system/backups`; `/settings/jobs` →
`/system/tasks`; `/settings/logs` → `/system/events`; `/settings/about` → `/system/status`; `/settings/main` and
`/settings/network` → `/settings/general`; `/settings/downloadclients` → `/downloaders/qbittorrent`;
`/settings/docker` and `/downloaders/dockerhub` → `/downloaders/containers`.

## 7. Background jobs and events

Sections 3.4 to 3.6 and 3.8.

## 8. Acceptance tests

| # | Test | Passes when |
|---|---|---|
| 1 | Clean install on amd64 and arm64 | All healthy, no root processes in Castrarium containers, setup refused without token |
| 2 | Flush Redis with a command queued and one running | Nothing is lost; the next starts within 5 s |
| 3 | Restart with a daily task 3 days overdue | It runs within 3 minutes, once |
| 4 | Press Run twice | One command |
| 5 | Kill the worker mid-command | Row `orphaned`, task queued again; `WorkerCheck` shows while down |
| 6 | Backup with password, install into an empty stack, restore | Users, library, indexers, settings, history and secrets work |
| 7 | Same without a password | Listed secrets blank, everything else restored |
| 8 | Restore a corrupt or newer backup | Refused; running database unchanged |
| 9 | Upgrade with a pending migration | An `update` backup exists; if it cannot be written, no migration runs |
| 10 | From app and worker, ask the controller for an unknown service, image, privilege or mount outside the roots (including by symlink) | Refused; nothing created |
| 11 | From app, worker, grabber, cfsolver | Socket proxy unreachable; from cfsolver, Postgres and Redis too |
| 12 | Stop the VPN tunnel | Torrents pause within 90 s, grabs go pending, health and notification raised; all resume after |
| 13 | `docker restart` Gluetun | qBittorrent WebUI reachable again without a person |
| 14 | Update to a release with a broken service | Previous images running again, error shown |
| 15 | SIGTERM during an import | Completes or retries; exit code 0 |
| 16 | Every GET response and log output, with a canary in every secret field | Canary only on the API key screen; database shows only `enc:` values |
| 17 | Cross-origin POST with a session cookie | 403 |
| 18 | Set a URL base and open every page, asset, API base and hub | All work under it |
| 19 | OIDC against a test provider; External from an untrusted address | Owner signs in; External refused |
| 20 | Outbound proxy on | Every outside call goes through it except the bypass list |
| 21 | A Sonarr client connects to `/sonarr/signalr/messages`, then a grab happens | It receives the queue update |
| 22 | Open every URL in section 6 | Right page, no 404 |
| 23 | Import graph test | `internal/controller` only reachable from `cmd/controller` |
| 24 | Set another download client host through the screens, each compatible API, an import and a restored backup | Refused or ignored with a message; qBittorrent is still only reachable through Gluetun |

## 9. Decisions for the owner and facts to verify

Decisions for the owner: none. Settled: qBittorrent only behind Gluetun (3.15); no analytics (3.10).

Verify before building:

| # | Fact |
|---|---|
| V1 | Gluetun control server routes, authentication and forwarded-port route at the pinned version (no upstream source here) |
| V2 | The pinned socket proxy exposes every Docker API area the controller needs, including events |
| V3 | The Next.js start-time path replacement of 3.17 works for the pinned Next.js version |
| V4 | A `pg_dump` for the bundled PostgreSQL major is available in the app and worker base images |
| V5 | OIDC callback `/signin-oidc` is the framework default Sonarr relies on; the source sets no other |
