# Design: download pipeline

Status: **agreed** (28 December 2026) · Issue: [#728](https://github.com/Fouchger/Castrarium/issues/728) · Review: [#555](https://github.com/Fouchger/Castrarium/issues/555) · Based on `dev` at `f18ce56`

Amended by [#777](https://github.com/Fouchger/Castrarium/issues/777) (proposed until merged): the changes are listed in
[the design index](README.md#changes-to-the-agreed-designs).

Companion: [decision engine](decision-engine.md). Together they describe the rebuilt core. Indexers, naming,
authentication and most of the UI are kept.

## 1. The problem

The application does not hang together because no single thing owns "what is happening to this title".

| Fact | Held today in | Result |
|---|---|---|
| Was it asked for? | `media_request` | Handed over by an unsaved goroutine; lost on failure (#683) |
| Is it wanted? | `movie_library`, `episode` | Request and library disagree (#691) |
| Is it downloading? | qBittorrent categories, matched back by hash or exact name | Downloads orphaned (#595) |
| Do we have it? | library tables, `media` table, media server scans | They drift apart (#685, #719) |
| What happened? | `download_history`, used as both log and state | Re-imports, false success (#600, #604) |

On top of that, the same job is implemented up to four times (movie, series, Grabber IRC, indexer search page),
mostly inside HTTP handlers.

## 2. Goals

1. **One record per download**, saved before anything is sent to qBittorrent, moved through explicit states until
   the file is in the library or the download has failed.
2. **One path for every media type** (movies, series, music, books). They differ only in what a release maps to.
3. **One way in.** Automatic search, RSS, interactive search, IRC and cross-seed all use the same decision and grab
   services.
4. **Library files are the truth.** Request status, badges and media server state are derived from them.
5. **Survives restarts and failures.** Every step can be repeated safely.
6. **Cannot destroy media.** See the invariants in section 7.

Not in scope: usenet, a second download client, 4K duplicate libraries. The interfaces leave room for them.

The rest of this document is written with movies and series. [Music](music.md) and [books](books.md) use the same
record, states, services and invariants; their mapping and import rules are in those documents.

## 3. Structure

```
internal/core/
  media/      what a release can be for: a movie, episodes, albums or a book
  release/    release name parser                     (decision-engine.md)
  decision/   matching, rules, ordering               (decision-engine.md)
  grab/       turn an approved release into a tracked download
  track/      download state machine and qBittorrent reconciliation
  importer/   choose files, place them, record them
  library/    the only writer of "we have / do not have this file"
  events/     persisted events and their consumers
  sched/      persisted schedule: RSS sync, searches, refreshes
```

Rules:

- `internal/httpapi` only parses requests, checks permissions and calls a core service.
- `internal/core` never imports `httpapi`. A test walks the import graph and fails on a violation.
- qBittorrent sits behind a `DownloadClient` interface (`Add`, `List`, `Files`, `Remove`), so tracking can be tested
  with a fake.

Containers follow the [target architecture](target-architecture.md): the **app** serves the API, including
interactive grab and `release/push`; a new **worker** runs tracking, import and the schedule from the same
`internal/core` packages. The **Grabber** stops grabbing: it keeps IRC,
announce filtering and cross-seed matching, and sends candidates to the app with `POST /api/v1/release/push`, as
autobrr does with Radarr and Sonarr. It then needs no job queue and no import of the HTTP layer (#596, #602).

The push contract:

- authenticated with the app's API key;
- idempotent: the same download URL or info hash is answered with the earlier result;
- answers `grabbed`, `pending`, `rejected` with reasons, or `error`;
- the Grabber keeps a bounded retry queue for when the app is down, so announcements are not lost;
- the app, which now does the fetching, only fetches from the indexer's own hosts (#672).

```mermaid
flowchart LR
  R[Request] --> L[(Library: wanted)]
  S[Search / RSS / interactive / push] --> D[decision]
  L --> D
  D --> G[grab] --> T[(download)]
  T --> C{{qBittorrent}}
  C --> K[track] --> I[importer] --> F[(Library: files)]
  F --> E[(events)]
  E --> R2[request status]
  E --> M[media server refresh]
  E --> N[notifications and Connect]
```

## 4. Data model

Added to the existing schema. Existing library tables stay.

```sql
CREATE TABLE download (
  id            BIGSERIAL PRIMARY KEY,
  info_hash     TEXT NOT NULL,              -- known before the torrent is added
  media_type    TEXT NOT NULL,              -- 'movie' | 'series' | 'music' | 'book' | 'none' (unmanaged, section 5.7)
  movie_id      INT REFERENCES movie_library(id) ON DELETE SET NULL,
  series_id     INT REFERENCES series_library(id) ON DELETE SET NULL,
  state         TEXT NOT NULL,              -- section 5
  state_reason  TEXT NOT NULL DEFAULT '',
  warnings      JSONB NOT NULL DEFAULT '[]',
  title         TEXT NOT NULL,              -- release title
  release       JSONB NOT NULL,             -- parsed release and indexer facts at grab time
  indexer_id    INT,
  source        TEXT NOT NULL,              -- search | rss | interactive | push | adopted | manual | filter
  kind          TEXT NOT NULL DEFAULT 'acquire',  -- acquire | cross_seed (section 5.6)
  content_path  TEXT,
  library_located BOOLEAN NOT NULL DEFAULT false, -- its data is in a library folder: never delete
  attempts      INT NOT NULL DEFAULT 0,
  next_attempt_at TIMESTAMPTZ,
  added_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX download_active_hash ON download (info_hash)
  WHERE state NOT IN ('failed','removed','ignored');

CREATE TABLE download_episode (             -- what a series download is expected to deliver
  download_id BIGINT REFERENCES download(id) ON DELETE CASCADE,
  episode_id  INT REFERENCES episode(id) ON DELETE CASCADE,
  PRIMARY KEY (download_id, episode_id)
);

CREATE TABLE download_file (                -- the import plan and its progress
  id          BIGSERIAL PRIMARY KEY,
  download_id BIGINT REFERENCES download(id) ON DELETE CASCADE,
  source      TEXT NOT NULL,
  destination TEXT,
  episode_ids INT[] NOT NULL DEFAULT '{}',  -- what this file delivers
  replaces    TEXT[] NOT NULL DEFAULT '{}', -- library files it supersedes
  backups     TEXT[] NOT NULL DEFAULT '{}', -- where those went
  status      TEXT NOT NULL,                -- planned | placed | recorded | rejected | skipped
  reason      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE pending_release (...);         -- delayed by a delay profile, or client unavailable
CREATE TABLE event (id BIGSERIAL PRIMARY KEY, type TEXT, payload JSONB, created_at TIMESTAMPTZ);
CREATE TABLE event_delivery (event_id BIGINT, consumer TEXT, attempts INT, done_at TIMESTAMPTZ, next_attempt_at TIMESTAMPTZ);
CREATE TABLE schedule (name TEXT PRIMARY KEY, last_run_at TIMESTAMPTZ, next_run_at TIMESTAMPTZ);
```

The links a `music` or `book` download needs (artist, albums, book, format) are in [data-model.md](data-model.md).

`download_history` remains the log shown to users and gains `download_id`. Nothing reads it to decide state.
`release_blocklist` gains series support.

## 5. Download lifecycle

```mermaid
stateDiagram-v2
  [*] --> grabbing: record written
  grabbing --> downloading: client confirms the hash
  grabbing --> failed: client rejects it
  downloading --> import_pending: complete
  downloading --> failed: user marks failed, or stall limit
  import_pending --> importing
  importing --> imported
  importing --> import_pending: temporary error, retry with backoff
  importing --> import_blocked: needs a person
  import_blocked --> importing: manual import
  import_blocked --> failed: remove and blocklist
  imported --> removed: seeding rule met, or torrent gone
  failed --> downloading: torrent reappears
  downloading --> ignored: user ignores
  failed --> [*]
  removed --> [*]
```

States follow Radarr's `TrackedDownloadState`, but are stored in the database instead of a memory cache.

**In flight** means `grabbing`, `downloading`, `import_pending`, `importing` or `import_blocked`. Only these block
another grab. An `imported` torrent that is still seeding does not stop an upgrade. A partly imported pack blocks
only the episodes it has not yet delivered.

### 5.1 Grab

1. Take a transaction-level lock on the movie or series.
2. Reject if an in-flight download already covers the movie, or any of the episodes (#599).
3. Obtain the torrent **before** adding it: fetch the `.torrent` through the indexer's session, proxy and
   Cloudflare clearance (#645), following a redirect to a magnet if that is what comes back. Compute the info hash:
   from the raw bytes of the `info` dictionary (never re-encoded), or from the magnet (`btih` in hex or base32;
   `btmh` for v2). For hybrid and v2 torrents, store the id qBittorrent will report.
4. Ask qBittorrent for that hash **across all categories**. If it already has it, do not add: attach the record to
   it if nothing else owns it, otherwise reject.
5. Insert `download` as `grabbing`. Commit.
6. Add to qBittorrent, then confirm by asking for that hash. A 200 response alone is not success (#600).
7. Confirmed: `downloading`, write history, emit `download.grabbed`. Rejected: `failed` with the reason.

A crash between 5 and 7 is resolved by reconciliation: hash present means `downloading`; absent after a grace
period means retry, then `failed` (#605). No step ever matches a torrent by name.

**Adding a torrent never overwrites.** This holds for every add: automatic and manual grabs, `release/add`, a
Grabber client action and cross-seed. Before the add, each path the torrent would write (in the save path and the
incomplete folder) is checked. If a file is there, or another torrent in the client lists that path, the torrent is
added into a new empty folder of its own, named by its info hash, or refused. A magnet's files are unknown before it
is added, so a magnet always gets such a folder. `skip_hash_check` is refused when a file is already there. The only
files a new torrent may share are the ones cross-seed has just linked or copied for it (section 5.6).

### 5.2 Tracking

One loop, every 30 to 60 seconds: list torrents, match by hash in any category, update state.

| qBittorrent state | Meaning here |
|---|---|
| `downloading`, `forcedDL`, `metaDL`, `queuedDL`, `checking*`, `moving` | downloading |
| `stalledDL`, `error`, `missingFiles` | warning shown in the queue (as Radarr does) |
| `pausedDL`, `stoppedDL` | paused |
| `uploading`, `stalledUP`, `queuedUP`, `forcedUP`, `pausedUP`, `stoppedUP` | complete |

- A `grabbing` row is left alone for a grace period, so the loop cannot race the add.
- A torrent counts as gone only after it is missing from three successful listings **and** a lookup by hash. A
  failed or partial listing counts for nothing. Gone before import: `failed`, without blocklisting. Gone after
  import: `removed`. If a failed torrent returns, its record is revived.
- A torrent in our categories with no record is **adopted**: parsed, matched, and shown in the queue. It is
  imported only after the user confirms. A `failed` or `ignored` record stops its hash being adopted again.
- **Failure handling** (#597): "remove, blocklist and search again" is available on every queue item. An automatic
  stall limit is an extension beyond Radarr, off by default.

### 5.3 Import

1. Wait until the client reports complete and the content path exists.
2. Walk the content (file or folder). Unfinished markers or archives mean wait or block.
3. Run the import rules per video file (decision-engine.md, section 6).
4. Write the whole plan to `download_file`, including what each file delivers and replaces.
5. For each row:
   1. refuse a destination recorded against another title (#617);
   2. hardlink, or copy where hardlinks are impossible, to a temporary name in the destination folder, and check it;
   3. move each replaced file to the recycle bin, or to a backup name when there is no bin, **before** anything
      takes its name;
   4. rename the temporary file into place;
   5. record the library file and remove the backup.
6. When every row is recorded, in one transaction: set `imported` and emit `media.file_added`.

Every sub-step can be repeated. Rows left in `importing` are resumed at startup, and a failure between 3 and 4
restores the backup. Permission, ownership or extras errors after the file is in place are warnings, not a failed
import (#620).

A file whose quality cannot be told from its name is probed for media information. A library file of unknown
quality is never replaced automatically (#635).

The torrent is left where it is, under its own name. See decision D1.

Partial season packs import what passes; the rest is listed on the queue item and the download stays
`import_blocked` until resolved (#606, #632). Manual import uses the same plan and the same steps (#601).

### 5.4 Removal

After import, seeding limits are applied by one service in the worker. It removes a torrent and its data only when
all of these hold:

- the rule is met;
- the data is under the download root and the record is not `library_located`;
- no other torrent in the client, in any category, uses any of the same files.

It replaces the Grabber's share-limit engine and gives the rules an API and UI (#667, #668). qBittorrent's own
global and category share actions are set to stop, never "remove with files". An unmanaged download (section 5.7)
and a cross-seed have nothing to import, so for them "after import" means "after the download is complete".

The qbit_manage recycle bin and orphaned-file handling ([grabber.md](grabber.md)) are built under these limits:
they act only on files that are under the download root, in no root folder and referenced by no torrent in
qBittorrent and no unfinished download, only after a minimum age, and never while qBittorrent is unreachable. Orphaned files are reported by
default; moving them to an orphaned folder, and deleting them after a set number of days, is opted into.

### 5.5 Removing a title or its files

All removal goes through `library`: in-flight downloads for it are set to `ignored` (and removed from the client
if the user asks) and history is kept (#630, #631, #633). Removing files one at a time, and every automatic removal,
deletes only files recorded for that title, and folders only when empty.

When a person removes a title **with its files**, the whole title folder goes, as in Radarr and Sonarr (to the
recycle bin when one is set). This never happens when the folder is a root folder or holds another title (#766), and
the confirmation lists what will go. A caller of a source application's API
who asks to delete files is answered as that application answers, with no list; the same refusals and the recycle
bin still apply. A torrent whose data is inside the folder (`library_located` or not) is named
there and first removed from qBittorrent without its data; the files then go with the folder. If qBittorrent cannot
be reached, nothing is deleted.

**Protected folders** are the download root and every save, incomplete, category and cross-seed link folder, the
watch folders, `appdata`, `config`, the scripts folder and the install folder. The one part of the install folder that
is not protected is what lies below its `data/` folder, where the default library folders are; `data/` itself is not
available, because it holds the download root. Paths are compared after symlinks are resolved, when saved and again at
the moment of use.

- A root folder may not be the filesystem root, and may not equal, contain or be inside a protected folder.
- A title's path, when set (screen, API, import), must be below a configured root folder. Radarr and Sonarr accept
  any path; here that folder is first added as a root folder.
- "Delete with files" checks both again before it removes anything, and refuses a folder that is not below a root
  folder, is the filesystem root, or equals, contains or is inside a protected folder.
- The media recycle bin may not be the filesystem root, and may not equal, contain or be inside a root folder or a
  protected folder. It is checked when
  saved, at start and before each clean-up, and clean-up by age deletes only what Castrarium recorded putting there
  (`recycle_item`).
- The qBittorrent maintenance recycle and orphaned folders of section 5.4 are the one exception: each is its own
  folder strictly inside the download root, holding no torrent's data.

An existing setup that breaks a rule raises a health error, and the deletion or clean-up it affects is refused
until it is fixed.

### 5.6 Cross-seed

Cross-seed is not a grab: the title is already owned, so it does not go through the decision rules.

- Compare the candidate's **file list** (names and sizes) with the existing data, as cross-seed does. Size alone is
  not enough (#669).
- Link the matching files into a separate link folder. Never point a new torrent at another torrent's files.
- Add it stopped, recheck, and start only at 100%. Otherwise remove the torrent and its links. cross-seed's two
  exceptions (skipping the recheck, and partial or season-pack matches) are kept, but then every file the new torrent
  may write to is a copy, never a link ([grabber.md](grabber.md), section 3.4). "May write to" means every file
  touching any piece the recheck did not pass, whether the file is missing or merely differs.
- Record it with `kind = cross_seed`. No file is imported: the record moves to `imported` when the recheck reaches
  100%, and emits no library events.

### 5.7 Unmanaged downloads

A grab that matches nothing in the library (from the indexer search page, or a Grabber filter action that adds to
the client) is recorded with `media_type = none`, in its own category. It is tracked and seeding rules apply, but it
is never imported. The user can adopt it into a title, which makes it an ordinary download at `import_pending`
(or `downloading`). One that nobody adopts moves to `imported` when it completes, so seeding rules and removal apply
as for any other; it emits no library events.

## 6. Handover to requests, media servers and notifications

Events are written in the same transaction as the change that caused them, then delivered to each consumer with
retry. Nothing is lost if the app restarts.

| Event | Consumers |
|---|---|
| `request.approved` | **fulfil**: ensure the title is in the library and monitored, then search. Retries; failure is shown on the request (#683) |
| `download.grabbed`, `download.failed`, `download.import_blocked` | history, request status, notifications |
| `media.file_added`, `media.file_removed`, `media.removed` | request status, media server refresh, notifications and Connect |

**Request status is a calculation, not a stored decision.** One function takes a title and returns its status from
the library files and active downloads: pending, approved, processing, partially available, available, failed,
deleted. It runs on every event above and on a nightly sweep, and is the only writer of `media.status` (#685,
#686, #719). Media server scans record "seen on the server" separately and never overwrite library truth.

Every media type reaches this through one `library` interface, so a consumer does not care which it is.

Two additions, both as Seerr behaves. A title that is **not** in our library but is on the media server counts as
available. A manual "mark available, processing, pending or unknown" is stored as `status_override` and holds until
the next file change for that title. Neither makes a media server scan change library truth.

## 7. Safety invariants

Each has a test that must pass before the old code is removed.

1. Castrarium never writes, renames or moves anything inside a torrent's save path, and never writes into a file a
   torrent is seeding. No torrent is added where it could write into an existing file (section 5.1). When tags or metadata are written, import copies instead of hardlinking; rewriting a
   hardlinked library file writes a new file and replaces the library link. An import script is handed a copy, never
   the seeding file. (The orphaned-file handling of section
   5.4 touches only files no torrent refers to.) One exception: a category rule the user turns on may have
   qBittorrent move a torrent whose files are in no root folder and are shared with no other torrent or unfinished
   download, to a folder outside every root folder.
2. Torrent data is deleted only through qBittorrent, only under the download root, and only after import (or
   completion, for unmanaged and cross-seed records) or when the user removes a download that was never imported.
   A rule the user turns on may also remove a never-imported download whose tracker reports it unregistered; it is
   then marked `failed` and searched for again.
   The same applies to a failed or stalled download when the user turns on "Remove failed" or the stall limit. Two cases are not deletions through qBittorrent: recycled and
   orphaned files (section 5.4, under its limits) and a person removing a title with its files (section 5.5).
3. A library file is removed only after its replacement is in place.
4. A file referenced by more than one episode is removed only when all of them are replaced (#626).
5. Only the extensions allowed for the media type are imported (#611): video and subtitles for movies and series;
   audio, artwork, lyrics and cue sheets for music; ebook and audiobook formats, artwork, `.opf` and `.cue` for books.
   For movies and series, "Import Extra Files" also imports the extensions the user lists, exactly as Radarr and Sonarr
   do ([movies](movies.md), extra files). An extra file is never treated as the movie or episode: it replaces no media
   file and marks nothing as downloaded.
6. The root folder must exist and be the expected mount before anything is written (#616).
7. Replaced files go to the recycle bin when one is set.

## 8. Migration

Each step is one or more pull requests into `dev`, and the application keeps working after each. An issue is listed
at the step where the old code path is actually replaced.

| Step | Content | Done when | Closes mainly |
|---|---|---|---|
| 0 | Safety patches in the current code (below) | Tests for invariants 1, 2, 4, 5 pass | #594, #596, #611, #626, #635 |
| 1 | Database backup and restore; `core` skeleton, new tables, `DownloadClient` interface and fake; import boundary test | Backup restores; migrations apply to a copy of a real database | #718, #724 |
| 2 | Parser and fixtures. No behaviour change | Fixture gate passes | none yet |
| 3 | Series identity: numbering migration, absolute and scene numbers, stored ids (decision D2) | Every existing episode mapped or reported; files and history kept | #629, #636, #684 |
| 4 | Decision engine: run beside the old one, review differences, **switch over** | Differences explained; old matching deleted | #607, #612, #613, #614, #624, #625, #628 |
| 5 | `grab`, `track` and `importer` **together**, with manual import, queue page and backfill. Existing notifications and refresh calls are kept | Invariants 3, 6, 7; folder, season pack, restart and crash tests | #595, #597, #599, #600, #601, #603, #604, #605, #606, #610, #616, #617, #618, #620, #627, #632 |
| 6 | Events, request fulfilment, status calculation, title removal, media server path mappings | Request-to-available test end to end | #608, #630, #631, #633, #683, #685, #686, #691, #719 |
| 7 | Removal service; delete the share-limit engine | Invariant 2 with shared data | #667, #668 |
| 8 | RSS sync, pending releases, parallel search with limits | RSS grabs a new release without a search | #598, #641, #642, #646 |
| 9 | `release/push`, new cross-seed path; delete the Grabber's grab code | No grab logic outside `core` | #602, #669, #672 |

**Step 0 in detail.** These stop data loss that exists today:

- stop moving or renaming torrents after import;
- never delete torrent data whose content path is inside a root folder (this covers torrents already moved);
- set qBittorrent's share actions so they never remove files;
- allow only video and subtitle extensions;
- do not delete a file that other episodes still use;
- do not auto-replace a file of unknown quality;
- turn cross-seed injection off until step 9;
- stop the Grabber taking the app's jobs.

**Backfill (step 5)**, in this order:

1. A hash with an imported event in history, or in a `*-complete` category: `imported`.
2. A grabbed hash not imported: in flight, using the grab's data.
3. Anything whose content path is inside a root folder is also flagged `library_located`.
4. Other torrents in our categories with no history are adopted and wait for confirmation.
5. History with no torrent stays history.

**Not covered by this design:** add-movie defaults (#621), the calendar feed (#622), library import's monitor
choice (#634), and custom formats until after step 4 (#615). Wiki pages (#639) are updated with each step.

## 9. Testing

- State machine and import tested with the fake client and a temporary file system: folders, season packs, wrong
  files, full disk, permission errors, a crash after each step.
- One end-to-end test with a real qBittorrent container and a locally generated torrent: request, grab, complete,
  import, available, remove.
- Database tests run in CI (#560).

## 10. Decisions (accepted 28 December 2026)

| # | Question | Decision |
|---|---|---|
| D1 | After import, stop moving the torrent into the library? This reverses #392. | **Yes.** Radarr and Sonarr never do this. Where download and library are on one filesystem, hardlinks mean no extra space. Across filesystems a copy uses double space until seeding ends, which is the cost of not risking the library. |
| D2 | Which numbering for series: TVDB or TMDB? | TVDB (decision-engine.md, section 5). |
| D3 | Does the Grabber stop grabbing and only push to the app? | **Yes.** |
| D4 | Where does pipeline state live? | **Decided** ([target architecture](target-architecture.md)): only in Postgres. Redis stays, to wake the worker, limit rates and cache; losing it loses no data. |
