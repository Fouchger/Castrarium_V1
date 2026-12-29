# Team plan and control rules

Three developers build the [target architecture](../design/target-architecture.md). Read this page, the
[design index](../design/README.md) with the documents for your area, then your own
brief. If a brief and the design disagree, the design wins: raise it.

| Developer | Owns | Brief |
|---|---|---|
| 1 | Download pipeline, worker, events and notifications, downloaders, Grabber, cross-seed; later subtitles | [developer-1-pipeline.md](developer-1-pipeline.md) |
| 2 | Release parsing and matching, series numbering, indexers, solver, library parity; later music and books | [developer-2-decisions.md](developer-2-decisions.md) |
| 3 | CI, platform, security, database safety, Seerr features, purple Sonarr frontend | [developer-3-platform-ui.md](developer-3-platform-ui.md) |

Controller: **Fouchger**, helped by Claude on request (see "Control" below).

## Rules for everyone

1. One **batch**, one branch, one worktree, one pull request into `dev`. A batch is the related issues listed together
   in a brief. Name the branch `issue-<n>-short-name` after its first issue, and commit each issue separately. Never
   commit on `dev`.
2. Assign every issue of the batch to yourself before starting, and keep their board status current on
   [board #11](https://github.com/users/Fouchger/projects/11).
3. The pull request names each issue with its own keyword (`Closes #1, closes #2`, or `Part of #3` for one left
   open), passes CI, is squash merged, and is approved by Fouchger.
4. One review and one CI run per batch is the aim, so do not open a pull request per issue. Leave out an issue which
   turns out to be blocked, and say why on it. A data-loss or security fix need not wait for the rest of its batch.
   Rebase on `dev` before asking for review.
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
| Queries in `internal/db` and handlers in `internal/httpapi` | owner of the feature | Developer 3 owns the database connection and migration runner |
| Media server scanners (`plexsync`, `jellyfinsync`, `embysync`) | 1 | Developer 3 owns the API clients |
| Any other package or screen | owner of the issue that needs it | Ask the controller if two issues collide |
| `internal/httpapi/server.go`, `web/src/i18n/locale/en.json` | shared | Add only your own lines; rebase before merge |
| `internal/core/media` and the types passed between parsing, decision and grab | 1 and 2 | Both approve changes |
| `web/` shell, theme, shared components | 3 | 1 and 2 build their own feature screens with these |
| `docs/design/` | controller | Change by pull request only |

## Sequence and handovers

| Phase | Developer 1 | Developer 2 | Developer 3 |
|---|---|---|---|
| A | Stop data loss | Parser test cases and parser | CI and database safety |
| B | Core foundation | Series identity | Urgent platform, security and Seerr work |
| C | Grab, track, import, worker | Matching and rules | Platform and containers |
| D | Request to available, notifications | Indexers and solver | Security |
| E | Downloaders, Grabber, cross-seed | RSS sync | Theme, shell, frontend quality |
| F | Subtitles (gated) | Library parity | Seerr features |
| G | | Music, then books (gated) | Documentation |

The table gives the overall order; each brief splits it into numbered batches. Developers do not have to move together.

| Waiting | Needs | From |
|---|---|---|
| 2, RSS sync (#598) | Scheduler and grab service | 1 |
| 1, worker process (#735) | Core skeleton (#734); then 3 adds the container (#736) | 1, 3 |
| 2, series identity | Review of the episode-row changes | 1 |
| 2, library screens | Theme and shell (#737, #738) | 3 |
| 3, restyling queue, search or library pages | Those pages merged | 1, 2 |
| 3, worker container (#736) | Worker process (#735) | 1 |
| 1, Web Push (#697) | A registered service worker (#712), or hide the controls | 3 |
| 3, System pages (#740) | Persisted scheduler (#571) | 1 |

**Gate:** subtitles, music and books start only when every P0 and P1 issue in all three briefs is closed, not
counting the review module issues (their P2 and P3 sub-issues do not hold the gate). Each starts
with a design pull request.

A new issue belongs to the developer who owns that area; a controller review adds it to a batch in their brief.

**Status on 29 December 2026:** phase A is finished for Developers 1 and 2, apart from #611 and #635 which finish with
the import rules. Developer 3 has finished CI, migration protection and database upgrades; the backup page remains
(#718). Developer 1 can start the core foundation (#734). The controller holds #751 (final acceptance), #555 (review
umbrella), #777 (design documents) and #792 (these briefs).

## Coverage: the application we agreed

Finished means every row is true on a clean install.

| Part of the design | Who | Main issues | Finished when |
|---|---|---|---|
| Only qBittorrent, Gluetun, PostgreSQL 19, Redis and the socket proxy run unmodified | 3 | #566, #575, #717 | Compose files match the design's container table, versions pinned |
| `app` serves the web and API; `worker` does all background work; `grabber` only pushes | 1, 3 | #735, #736, #602, #760 | No scheduled work in `app`; no grabbing or importing in `grabber` |
| State in Postgres only; Redis loses nothing | 1 | #571, #735, #761 | Flushing Redis loses no job or download |
| Only `controller` reaches Docker; VPN checked through Gluetun | 1, 3 | #557, #735 | App, worker and grabber have no Docker access |
| Seerr: discover, search, requests, issues, watchlist, quotas | 3 | #689, #694, #696, #741 | Seerr comparison table has no gap |
| Seerr: users, sign-in, permissions, media server sync | 3 | #576, #690 | Sub-issues closed |
| Request status and notifications | 1 | #683, #686, #742, #761 | Request reaches available end to end |
| Radarr movies | 2, 1 | #609 | Sub-issues closed |
| Sonarr series | 2, 1 | #623 | Sub-issues closed |
| Queue, tracking, import, failed downloads | 1 | #593, #759 | Safety invariants and end-to-end test pass |
| Profiles and custom formats | 2 | #615, #745 | Upstream decision test cases pass |
| Connect, tasks, backups, events, logs, health | 1, 3 | #571, #718, #740 | System pages work; a backup restores |
| Prowlarr indexers, Jackett definitions | 2 | #640, #648 | Sub-issues closed; definitions can be updated |
| Our own Cloudflare solver | 2 | #655, #656 | Contract tests pass |
| autobrr, cross-seed, qbit_manage features | 1 | #671, #674, #669, #673 | Grabber comparison table has no gap |
| Sonarr 5 look, purple theme, logo, light and dark | 3 | #737, #738, #739 | Every page is inside the shell |
| Every source URL works | 3 | #703 | URL test passes |
| Import lists, metadata files, add and edit options | 2 | #743, #744, #746 | Behaves as Sonarr and Radarr |
| Subtitles (Bazarr) | 1 | #748 | Designed, built, `castrarium-subtitles` optional |
| Music (Lidarr) | 2 | #749 | Designed and built |
| Books (Readarr, Hardcover) | 2 | #750 | Designed and built |
| No Usenet | 2 | #654 | Usenet cannot be added |
| Licence ledger correct | all | rule 6 | Every ported file has a notice row |

The last step is [#751](https://github.com/Fouchger/Castrarium/issues/751): the controller demonstrates every row and
reviews the running application against its sources again.

The gap issues came from the design and the Phase 4 review's comparison tables. That review did not cover
subtitles, music or books, so #748 to #750 will grow into their own issue lists once designed.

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
- progress against the sequence and the coverage table, and which handover is blocking someone;
- every open issue is in exactly one brief;
- that the board matches reality.
