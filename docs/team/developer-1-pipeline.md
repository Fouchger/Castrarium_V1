# Developer 1: download pipeline

You make a release travel safely from grab to library file, run everything in the background, and own the downloaders and the Grabber.

Read first: [team rules and coverage](README.md), [target architecture](../design/target-architecture.md), [pipeline design](../design/download-pipeline.md) (its section 7 safety invariants are not negotiable).

**You own:** `internal/core/{grab,track,importer,library,events,sched}`, `internal/{qbittorrent,mediaimport,grabber,jobqueue,jobs,notifications,connect,downloaders}`, `cmd/{worker,grabber}`; queue, history, wanted and downloader screens.
**You do not own:** release parsing, matching and indexers (Developer 2); compose, CI, auth and the frontend shell (Developer 3).

## Every issue is done when

- its acceptance criteria are met and a test proves it;
- behaviour matches the source application that owns it, and source URLs work;
- ported files name their upstream file and commit, with a `NOTICE.md` row;
- the wiki and `docs/` describe what changed;
- CI passes, Fouchger approves, the board is up to date.

## Your work, in order

Work top to bottom. Within a phase take P0, then P1, P2, P3. If an issue is blocked, say why on it and take the next.

### Phase A: stop data loss

Start now. Done when tests for invariants 1, 2, 4 and 5 pass and cross-seed injection is off.

| Issue | Priority | Task |
|---|---|---|
| #594 | P0 | Imported torrents are moved into the library, so torrent removal deletes files |
| #596 | P0 | Grabber takes the app's search and grab jobs off the shared queue and fails them |
| #611 | P0 | Executable or archive downloads are imported and delete the existing movie |
| #626 | P0 | Upgrading one episode deletes a multi-episode file that holds others |

### Phase B: core foundation

Needs #718 and #724 from Developer 3. Done when migrations apply to a copy of a real database.

| Issue | Priority | Task |
|---|---|---|
| #734 | P0 | Core skeleton, download tables and DownloadClient interface |
| #572 | P2 | Business logic lives in httpapi, and the grabber imports the HTTP layer |
| #571 | P2 | Scheduler is in memory, so daily jobs may never run |

### Phase C: grab, track and import (pipeline steps 5)

Includes the end-to-end test with a real qBittorrent container. Done when folder, season pack, restart and crash tests pass and the worker runs all background work.

| Issue | Priority | Task |
|---|---|---|
| #595 | P0 | Grabs without a captured torrent hash are never imported and are re-grabbed |
| #597 | P1 | No failed or stalled download handling for movies or series |
| #599 | P1 | Duplicate-grab guard is racy and unaware of season packs |
| #600 | P1 | A rejected qBittorrent add is recorded as a successful grab |
| #601 | P1 | Import has no checks and no manual import: wrong or junk files are accepted |
| #603 | P1 | Queue page shows raw torrents only, with no status, errors or actions |
| #604 | P2 | Import is not idempotent: a failed recategorise re-imports every 2 minutes |
| #605 | P2 | Crash or disconnect between adding the torrent and writing history orphans it |
| #606 | P2 | Season pack is marked imported even when nothing was imported |
| #610 | P0 | Movie downloads that are a folder are never imported |
| #616 | P1 | Import replaces the current file without checking it is an upgrade or the root exists |
| #617 | P1 | Two movies with the same folder name overwrite each other's files |
| #618 | P1 | Disk scan cannot see file types that import accepts, causing redownload loops |
| #619 | P2 | Deleting a duplicate copy bypasses the recycle bin |
| #620 | P2 | Permission or extras errors fail an import after the file has been replaced |
| #627 | P1 | Import never checks that the downloaded file is the episode that was grabbed |
| #632 | P2 | Multi-episode download marks only the first episode as downloaded |
| #633 | P2 | Removing a series strands its downloads and erases its history |
| #634 | P2 | Library import loses the Monitor choice on restart or a TMDB failure |
| #638 | P2 | Series grab and import pipeline has no tests |
| #723 | P2 | Several multi-step writes are not transactional |
| #726 | P2 | N+1 queries, whole-library loads and unindexed torrent hash lookups |
| #735 | P1 | Worker process: run tracking, import and scheduling outside the app |

### Phase D: request to available, events and notifications (step 6)

Done when a request reaches available end to end and every event survives a restart.

| Issue | Priority | Task |
|---|---|---|
| #683 | P1 | Approved requests that fail to reach the library are lost, with no retry |
| #685 | P1 | Availability is never re-checked against the media server |
| #686 | P1 | A show with one episode is marked fully available and cannot be requested |
| #691 | P2 | Requesting an unmonitored movie already in the library never searches |
| #698 | P2 | Request API accepts an already available movie and downloads it again |
| #719 | P1 | Removing library titles or files leaves requests and availability stale |
| #720 | P2 | Concurrent requests create duplicate requests or return HTTP 500 |
| #608 | P2 | Built-in media server refresh sends container paths and fails silently |
| #688 | P1 | Admins never receive pending-request alerts on email or personal agents |
| #692 | P2 | Selecting no notification types sends every type |
| #697 | P2 | Web Push is offered in the UI but cannot work |
| #742 | P2 | Seerr notification parity: email templates and media failed |

### Phase E: downloaders, Grabber and cross-seed (steps 7 and 9)

Covers the autobrr, cross-seed and qbit_manage features. Done when no grab logic is outside `core` and invariant 2 holds with shared data.

| Issue | Priority | Task |
|---|---|---|
| #602 | P1 | IRC instant-grab and indexer-search grabs are never imported |
| #652 | P2 | Resolve two-step downloads in cross-seed injection |
| #669 | P1 | Cross-seed injects on size alone and can re-download into the library |
| #672 | P1 | Any user in an announce channel can make Castrarium download an arbitrary URL |
| #667 | P1 | Share-limit rules cannot be created: no API and no UI |
| #668 | P1 | Share-limit pause calls an endpoint that returns 404 on qBittorrent 5 |
| #671 | P1 | The IRC client cannot reliably stay connected to real tracker networks |
| #673 | P2 | qbit_manage features are largely not integrated |
| #674 | P2 | autobrr filtering, actions and release history are largely not integrated |
| #675 | P2 | The Grabber Torznab endpoint is too minimal for external clients |
| #681 | P2 | The grabber engines have no tests |
| #570 | P2 | IRC definitions and filters saved in the UI do nothing until grabber restarts |
| #574 | P3 | Torznab URL shown in Grabber settings is not reachable from other machines |
| #587 | P2 | Grabber logs write tracker passkeys from failed download URLs |
| #588 | P2 | Installs seeded by older versions keep the qBittorrent login bypass |
| #666 | P1 | An unset CASTRARIUM_HOST_DIR makes the app create downloaders on stray host folders |
| #670 | P1 | VPN passwords containing $ are silently corrupted by Compose interpolation |
| #676 | P2 | Separate library and download mounts defeat hardlinks and can hide paths from qBittorrent |
| #677 | P2 | Every VPN, WebUI and Docker Hub secret is exposed to containers that do not need it |
| #678 | P2 | Changing the WebUI or torrenting port breaks access to qBittorrent |
| #679 | P2 | No VPN port forwarding support |
| #680 | P2 | The UI can disable the VPN kill switch, and gluetun restarts strand qBittorrent |
| #747 | P3 | Gluetun server selection and provider options |

### Phase F: subtitles

Only after every P0 and P1 in all three briefs is closed. Design first.

| Issue | Priority | Task |
|---|---|---|
| #748 | P3 | Subtitles module (Bazarr) |

## Review modules you close

Close each when all its sub-issues are closed and its comparison table has no open gap.

| Issue | Priority | Module |
|---|---|---|
| #593 | P0 | Review: Automation pipeline and module handover |
| #665 | P1 | Review: Downloaders (Gluetun, qBittorrent) and Grabber |

## Start your session with

> I am Developer 1. Read CLAUDE.md, docs/team/README.md, docs/team/developer-1-pipeline.md and docs/design/download-pipeline.md.
> Then take my next unblocked issue: assign it to me, work in a new worktree and branch, write the tests first,
> and open a pull request into dev.
