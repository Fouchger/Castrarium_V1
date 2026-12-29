# Developer 1: download pipeline

You make a release travel safely from grab to library file, run everything in the background, and own the downloaders and the Grabber.

Read first: [team rules and coverage](README.md), [target architecture](../design/target-architecture.md), [pipeline design](../design/download-pipeline.md) (its section 7 safety invariants are not negotiable).

**You own:** `internal/core/{grab,track,importer,library,events,sched}`, `internal/{qbittorrent,mediaimport,grabber,jobqueue,jobs,notifications,connect,downloaders,mediamanage,blocklist,plexsync,jellyfinsync,embysync}`, `cmd/{worker,grabber}`; queue, history, wanted and downloader screens.
**You do not own:** release parsing, matching and indexers (Developer 2); compose, `dockerctl`, CI, auth and the frontend shell (Developer 3).

## Every issue is done when

- its acceptance criteria are met and a test proves it;
- behaviour matches the source application that owns it, and source URLs work;
- ported files name their upstream file and commit, with a `NOTICE.md` row;
- the wiki and `docs/` describe what changed;
- CI passes, Fouchger approves, the board is up to date.

## Done

| Issue | Task | Pull request |
|---|---|---|
| #596 | Grabber no longer takes the app's jobs | #756 |
| #594 | Imported torrents stay in place | #752 |
| #758 | Cross-seed injection off | #765 |
| #626 | Multi-episode files are kept | #763 |
| #631 | Shared series folders are never deleted | #766 |
| #630 | Add Series folders and options | #768 |
| #688 | Request alerts reach approvers | #775 |
| #692 | No types ticked sends nothing | #778 |
| #698 | Available movies are refused | #782 |

## Your work, in order

Status on 29 December 2026. Each batch below is **one branch and one pull request** ([rule 1](README.md#rules-for-everyone)).
Take the batches top to bottom. Skip every issue shown as blocked: the [pipeline design](../design/download-pipeline.md#8-migration)
replaces its code at that step, so an earlier fix would be thrown away. A fix which cannot wait is added to step 0 by a
design pull request first.

### 1.1. Core foundation

Start here: everything from step 5 waits on it. Backup (#783) and migration protection (#779) are merged.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #734 | P0 | Core skeleton, download tables and DownloadClient interface | Open. No longer blocked |
| #571 | P2 | Scheduler is in memory, so daily jobs may never run | Open. No longer blocked |

### 1.2. Series folder safety

Can start now. Both use the shared-folder check from #766 and #768.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #773 | P2 | Library Import can rename a series folder when keeping a movie version | Open |
| #781 | P2 | Approving a series request fails silently when its folder is in use | Open |

### 1.3. Request handling

Can start now.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #720 | P2 | Concurrent requests create duplicate requests or return HTTP 500 | Open |
| #691 | P2 | Requesting an unmonitored movie already in the library never searches | Open. Design step 6, but small: may be fixed now |

### 1.4. Notifications and media server refresh

Can start now.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #784 | P2 | Pushbullet and Discord request alerts differ from Seerr | Open |
| #608 | P2 | Built-in media server refresh sends container paths and fails silently | Open. Design step 6, but small: may be fixed now |
| #690 | P1 | Jellyfin and Emby scheduled sync jobs | Open. Your part is the scheduled jobs; Developer 3 does the API clients. Use `Part of #690` |

### 1.5. qBittorrent login

Can start now.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #588 | P2 | Installs seeded by older versions keep the qBittorrent login bypass | Open |

### 1.6. IRC and Grabber safety

Can start now.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #671 | P1 | The IRC client cannot reliably stay connected to real tracker networks | Open |
| #672 | P1 | Any user in an announce channel can make Castrarium download an arbitrary URL | Blocked: design step 9 |
| #570 | P2 | IRC definitions and filters saved in the UI do nothing until grabber restarts | Open |
| #587 | P2 | Grabber logs write tracker passkeys from failed download URLs | Open |

### 1.7. Grab and record

Pipeline step 5. Includes the end-to-end test with a real qBittorrent.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #595 | P0 | Grabs without a captured torrent hash are never imported and are re-grabbed | Blocked: design step 5 |
| #599 | P1 | Duplicate-grab guard is racy and unaware of season packs | Blocked: design step 5 |
| #600 | P1 | A rejected qBittorrent add is recorded as a successful grab | Blocked: design step 5 |
| #605 | P2 | Crash or disconnect between adding the torrent and writing history orphans it | Blocked: design step 5 |

### 1.8. Track and queue

| Issue | Priority | Task | Status |
|---|---|---|---|
| #597 | P1 | No failed or stalled download handling for movies or series | Blocked: design step 5 |
| #603 | P1 | Queue page shows raw torrents only, with no status, errors or actions | Blocked: design step 5 |
| #604 | P2 | Import is not idempotent: a failed recategorise re-imports every 2 minutes | Blocked: design step 5 |
| #606 | P2 | Season pack is marked imported even when nothing was imported | Blocked: design step 5 |

### 1.9. Import checks

| Issue | Priority | Task | Status |
|---|---|---|---|
| #601 | P1 | Import has no checks and no manual import: wrong or junk files are accepted | Blocked: design step 5 |
| #616 | P1 | Import replaces the current file without checking it is an upgrade or the root exists | Blocked: design step 5 |
| #627 | P1 | Import never checks that the downloaded file is the episode that was grabbed | Blocked: design step 5 |
| #611 | P0 | Executable or archive downloads are imported and delete the existing movie | Partial (#762). The rest waits for design step 5 |
| #635 | P2 | Existing files without quality tags are treated as Unknown and replaced | Partial (#764). The rest waits for design step 5 |

### 1.10. Import file handling

| Issue | Priority | Task | Status |
|---|---|---|---|
| #610 | P0 | Movie downloads that are a folder are never imported | Blocked: design step 5 |
| #617 | P1 | Two movies with the same folder name overwrite each other's files | Blocked: design step 5 |
| #618 | P1 | Disk scan cannot see file types that import accepts, causing redownload loops | Blocked: design step 5 |
| #619 | P2 | Deleting a duplicate copy bypasses the recycle bin | Open |
| #620 | P2 | Permission or extras errors fail an import after the file has been replaced | Blocked: design step 5 |

### 1.11. Library records

| Issue | Priority | Task | Status |
|---|---|---|---|
| #632 | P2 | Multi-episode download marks only the first episode as downloaded | Blocked: design step 5 |
| #633 | P2 | Removing a series strands its downloads and erases its history | Blocked: design step 6 |
| #634 | P2 | Library import loses the Monitor choice on restart or a TMDB failure | Open |
| #723 | P2 | Several multi-step writes are not transactional | Open |
| #726 | P2 | N+1 queries, whole-library loads and unindexed torrent hash lookups | Open |

### 1.12. Worker and backfill

| Issue | Priority | Task | Status |
|---|---|---|---|
| #735 | P1 | Worker process: run tracking, import and scheduling outside the app | Blocked: after #734 |
| #759 | P1 | Backfill and adoption of existing downloads into the new download table | Blocked: design step 5 |
| #638 | P2 | Series grab and import pipeline has no tests | Blocked: design step 5 |

### 1.13. Request to available

Pipeline step 6.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #683 | P1 | Approved requests that fail to reach the library are lost, with no retry | Blocked: design step 6 |
| #719 | P1 | Removing library titles or files leaves requests and availability stale | Blocked: design step 6 |
| #685 | P1 | Availability is never re-checked against the media server | Blocked: design step 6 |
| #686 | P1 | A show with one episode is marked fully available and cannot be requested | Blocked: design step 6 |

### 1.14. Events and Seerr notifications

| Issue | Priority | Task | Status |
|---|---|---|---|
| #761 | P1 | Persisted events and one request status calculation | Blocked: design step 6 |
| #742 | P2 | Seerr notification parity: email templates and media failed | Open |

### 1.15. Removal service and share limits

Pipeline step 7. It replaces the Grabber's share-limit engine.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #667 | P1 | Share-limit rules cannot be created: no API and no UI | Blocked: design step 7, after step 5 |
| #668 | P1 | Share-limit pause calls an endpoint that returns 404 on qBittorrent 5 | Blocked: design step 7, after step 5 |

### 1.16. Cross-seed

Pipeline step 9.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #669 | P1 | Cross-seed injects on size alone and can re-download into the library | Blocked: design step 9 |
| #652 | P2 | Resolve two-step downloads in cross-seed injection | Blocked: design step 9 |

### 1.17. Grabber push

| Issue | Priority | Task | Status |
|---|---|---|---|
| #602 | P1 | IRC instant-grab and indexer-search grabs are never imported | Blocked: design step 9 |
| #760 | P1 | release/push endpoint and the Grabber's retry queue | Blocked: design step 9 |
| #572 | P2 | Business logic lives in httpapi, and the grabber imports the HTTP layer | Open |

### 1.18. qbit_manage and autobrr features

| Issue | Priority | Task | Status |
|---|---|---|---|
| #673 | P2 | qbit_manage features are largely not integrated | Open |
| #674 | P2 | autobrr filtering, actions and release history are largely not integrated | Open |

### 1.19. Grabber for outside clients

| Issue | Priority | Task | Status |
|---|---|---|---|
| #675 | P2 | The Grabber Torznab endpoint is too minimal for external clients | Open |
| #681 | P2 | The grabber engines have no tests | Open |
| #574 | P3 | Torznab URL shown in Grabber settings is not reachable from other machines | Open |

### 1.20. Web Push

Needs the service worker (#712, Developer 3).

| Issue | Priority | Task | Status |
|---|---|---|---|
| #697 | P2 | Web Push is offered in the UI but cannot work | Partial (#780 hid the controls). Delivery waits for #712 |

### 1.21. Subtitles

Only after every P0 and P1 in all three briefs is closed. Design first.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #748 | P3 | Subtitles module (Bazarr) | Open |

## Review modules you close

Close each when all its sub-issues are closed and its comparison table has no open gap.

| Issue | Priority | Module |
|---|---|---|
| #593 | P0 | Review: Automation pipeline and module handover |
| #665 | P1 | Review: Downloaders (Gluetun, qBittorrent) and Grabber |

## Start your session with

> I am Developer 1. Read CLAUDE.md, docs/team/README.md, docs/team/developer-1-pipeline.md and docs/design/download-pipeline.md.
> Then take my next unblocked batch: assign its issues to me, work in one new worktree and branch, one commit per
> issue with tests first, and open one pull request into dev which closes them all.
