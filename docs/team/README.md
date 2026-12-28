# Team plan and control rules

Three developers build the [target architecture](../design/target-architecture.md). Read this page, then your own
brief. If a brief and the design disagree, the design wins: raise it.

| Developer | Owns | Brief |
|---|---|---|
| 1 | Download pipeline: grab, track, import, worker, events, Grabber, cross-seed | [developer-1-pipeline.md](developer-1-pipeline.md) |
| 2 | Decisions: release parsing, matching, rules, series numbering, indexers | [developer-2-decisions.md](developer-2-decisions.md) |
| 3 | Platform, security, database safety, Seerr features, frontend | [developer-3-platform-ui.md](developer-3-platform-ui.md) |

Controller: **Fouchger**, helped by Claude on request (see "Control" below).

## Rules for everyone

1. One issue, one branch (`issue-<n>-short-name`), one worktree, one pull request into `dev`. Never commit on `dev`.
2. Assign the issue to yourself before starting, and keep its board status current on
   [board #11](https://github.com/users/Fouchger/projects/11).
3. The pull request says `Closes #<n>`, passes CI, is squash merged, and is approved by Fouchger.
4. Keep pull requests small. Rebase on `dev` before asking for review.
5. Stay in your own area. If you need a change in another developer's area, open an issue for them, or agree it on
   your issue first.
6. Ported code names its upstream file and commit, and gets a `THIRD_PARTY_LICENSES/<project>/NOTICE.md` row.
7. Behaviour matches the source application that owns the function; the look is Sonarr 5 in purple; source URLs
   work.
8. Do not test against a media library that cannot be restored until Developer 1's safety step is merged.
9. A change to the design is its own pull request to `docs/design/`, merged before the code that depends on it.

## Shared files

| File or area | Owner | Rule for others |
|---|---|---|
| `docker-compose*.yml`, `Dockerfile`, `.github/`, `install.sh` | 3 | Ask through an issue |
| `internal/db/migrations/` | whoever needs it | Take the next free number just before merge; never edit a merged file |
| `internal/httpapi/server.go`, `web/src/i18n/locale/en.json` | shared | Add only your own lines; rebase before merge |
| `internal/core/media` and the types passed between parsing, decision and grab | 1 and 2 | Both approve changes |
| `web/` shell, theme, shared components | 3 | 1 and 2 build their own feature screens with these |
| `docs/design/` | controller | Change by pull request only |

## Sequence and handovers

| Order | Developer 1 | Developer 2 | Developer 3 |
|---|---|---|---|
| First | Step 0: stop data loss | Step 2: parser and test cases | CI gates, database tests, backup and restore |
| Then | Step 1: core skeleton and tables | Step 3: series numbering | Security findings, platform findings |
| Then | Steps 5 and 6: grab, track, import, events | Step 4: matching and rules; indexer findings | Purple theme and Sonarr shell |
| Last | Steps 7 and 9: removal, push, cross-seed | Step 8: RSS and parallel search; custom formats | Worker container, Seerr features, URL redirects |

Step numbers are those in the [pipeline design](../design/download-pipeline.md), section 8.

| Waiting | Needs | From |
|---|---|---|
| 1, step 1 (new tables) | Backup and restore (#718), migration protection (#724) | 3 |
| 1, step 5 | Worker container; decision types agreed | 3, 2 |
| 2, step 3 | Review of the episode-row changes | 1 |
| 2, step 8 | Scheduler and grab service | 1 |
| 3, restyling queue or search pages | Those pages merged | 1, 2 |

After movies and series are reliable (all P0 and P1 findings closed): subtitles (3), music (2), books (1). Nobody
starts these earlier.

## Decisions (accepted 28 December 2026)

| # | Decision | Affects |
|---|---|---|
| D1 | Stop moving torrents into the library after import | 1, step 0 |
| D2 | TVDB numbering for series | 2, step 3 |
| D3 | The Grabber only pushes releases to the app | 1, step 9 |
| D5 | Add the `regexp2` dependency | 2, step 2 |
| D6 | Custom formats after the engine switch-over | 2, last |

## Control

Claude does not watch the repository between sessions. Direction is held by:

1. `CLAUDE.md`, which every developer's Claude session loads, pointing at the design and these briefs.
2. Fouchger's approval on every pull request.
3. A controller review: Fouchger opens a Claude session and says **"controller review"**.

On "controller review", Claude reads this page and checks, then reports without merging:

- each open pull request against the design, the author's area, and the rules above;
- work that has no issue, or an assigned issue with no activity;
- design changes made in code but not in `docs/design/`;
- progress against the sequence, and which handover is blocking someone;
- that the board matches reality.
