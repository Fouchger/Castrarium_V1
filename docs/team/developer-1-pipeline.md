# Developer 1: download pipeline

You make a release travel safely from grab to library file. Read the [team rules](README.md), then the
[pipeline design](../design/download-pipeline.md). The safety invariants in its section 7 are not negotiable.

**Yours:** `internal/core/{grab,track,importer,library,events,sched}`, `internal/qbittorrent`,
`internal/mediaimport`, `internal/grabber`, `cmd/grabber`, `cmd/worker` (new), the queue, history and wanted screens.
**Not yours:** release parsing and matching (Developer 2); compose, CI, auth, frontend shell (Developer 3).

## Work, in order

| # | Task | Issues | Done when |
|---|---|---|---|
| 1 | **Step 0: stop data loss.** Start now | #594, #596, #611, #626 | Tests for invariants 1, 2, 4, 5 pass. Cross-seed injection is off |
| 2 | Step 1: `core` skeleton, new tables, `DownloadClient` interface and fake, import boundary test | needs #718, #724 from Developer 3 | Migrations apply to a copy of a real database |
| 3 | Step 5: `grab`, `track`, `importer` together, manual import, queue page, backfill, worker process | #595, #597, #599, #600, #601, #603, #610, #616, #617, #618, #627 and the rest of #593 | Folder, season pack, restart and crash tests pass |
| 4 | Step 6: events, request fulfilment, one status calculation | #683, #685, #686, #691, #719 | Request-to-available test passes end to end |
| 5 | Step 7: one removal service; delete the share-limit engine | #667, #668 | Invariant 2 holds with shared data |
| 6 | Step 9: `release/push`, new cross-seed path; delete the Grabber's grab code | #602, #669, #672 | No grab logic outside `core` |

Also yours: the other findings under #593 and #665, except those the other briefs name.
Later: books (Readarr behaviour, Hardcover metadata).

## Start your session with

> I am Developer 1. Read docs/team/README.md, docs/team/developer-1-pipeline.md and
> docs/design/download-pipeline.md. Then take my next unblocked task: assign the issue to me, work in a new
> worktree and branch, write the tests first, and open a pull request into dev.
