# Developer 2: decisions and indexers

You make sure the right release is chosen, and that indexers return it. Read the [team rules](README.md), then the
[decision engine design](../design/decision-engine.md).

**Yours:** `internal/core/{release,decision}`, `internal/autosearch`, `internal/cardigann`, `internal/indexers`,
`internal/indexerproxy`, `tools/fixtures` (new), the indexer, profile and interactive search screens.
**Not yours:** grabbing, tracking, import (Developer 1); compose, CI, auth, frontend shell (Developer 3).

## Work, in order

| # | Task | Issues | Done when |
|---|---|---|---|
| 1 | **Step 2: test cases first, then the parser**, ported from Sonarr and Radarr. No behaviour change | prepares #612, #624, #625 | Every extracted case passes or is in `skip.json` with a reason |
| 2 | Step 3: series numbering, absolute and scene numbers. Developer 1 reviews row changes | #629, #636, #684 | Every episode mapped or reported; files and history kept |
| 3 | Step 4: matching and rules; run beside the old engine, review differences, switch over | #607, #612, #613, #614, #624, #625, #628 | Differences explained; old matching deleted |
| 4 | Indexer findings (can run beside 2 and 3) | #641 to #650, #715, #716 | Acceptance criteria in each issue |
| 5 | Step 8: RSS sync, pending releases, parallel search. Needs Developer 1's step 5 | #598, #646 | RSS grabs a new release without a search |
| 6 | Custom formats and languages | #615 | Model, rules and settings pages |

Agree the types passed to the grab service with Developer 1 in your first pull request.
Also yours: the other findings under #609, #623 and #640, except those Developer 1's brief names.
Later: music (Lidarr behaviour, MusicBrainz metadata).

## Start your session with

> I am Developer 2. Read docs/team/README.md, docs/team/developer-2-decisions.md and
> docs/design/decision-engine.md. Then take my next unblocked task: assign the issue to me, work in a new
> worktree and branch, extract the upstream test cases before writing code, and open a pull request into dev.
