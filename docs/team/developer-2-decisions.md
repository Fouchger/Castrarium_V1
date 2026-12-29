# Developer 2: decisions, libraries and indexers

You make sure the right release is chosen, indexers return it, and the movie, series, music and book libraries behave like their source applications.

Read first: [team rules and coverage](README.md), [target architecture](../design/target-architecture.md), [decision engine design](../design/decision-engine.md).

**You own:** `internal/core/{release,decision,music,books}`, `internal/{autosearch,cardigann,indexers,indexerproxy,cfsolver,models,naming,mediainfo,tvdb}`, `cfsolver-py/`, `tools/fixtures`; indexer, profile, library and interactive search screens.
**You do not own:** grab, tracking and import (Developer 1); compose, CI, auth and the frontend shell (Developer 3).

## Every issue is done when

- its acceptance criteria are met and a test proves it;
- behaviour matches the source application that owns it, and source URLs work;
- ported files name their upstream file and commit, with a `NOTICE.md` row;
- the wiki and `docs/` describe what changed;
- CI passes, Fouchger approves, the board is up to date.

## Done

| Issue | Task | Pull request |
|---|---|---|
| #733 | Upstream parser test cases and decision types | #755 |
| #767 | Decision types design | #769 |
| #753 | Release parser | #772 |
| #636 | Series TVDB and IMDb ids | #774 |
| #785 | Library episodes mapped to TVDB numbering | #786 |
| #791 | Scans keep recorded files with their episodes | #794 |
| #796 | Episode rows can be renumbered in place | #797 |
| #799 | A renumbered series refreshes from TheTVDB | #802 |

## Your work, in order

Status on 29 December 2026. Each batch below is **one branch and one pull request** ([rule 1](README.md#rules-for-everyone)).
Take the batches top to bottom. If a batch is blocked, take the next one which is not.

### 2.1. Series numbering

Developer 1 reviews the episode-row changes.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #800 | P1 | Renumber existing series and report what could not be mapped | Partly done on `issue-629-series-numbering`, no pull request. Include the point from the review on #802 |
| #721 | P2 | Series refresh never removes episodes deleted or renumbered upstream | Partly done on `issue-629-series-numbering`, no pull request |
| #684 | P1 | Season requests use TVDB numbering while the library uses TMDB numbering | Partly done on `issue-629-series-numbering`, no pull request |

### 2.2. Series matching

Run the new engine beside the old one, review the differences, then switch over.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #805 | P0 | Build the matching and rules engine in `internal/core/decision` | Open. First: the rest of this batch and 2.3 need it |
| #624 | P0 | Series matching accepts releases of a different series | Open |
| #625 | P0 | Season and episode parsing misreads releases and can grab the wrong content | Open |

### 2.3. Movie matching

| Issue | Priority | Task | Status |
|---|---|---|---|
| #612 | P0 | Release matching accepts TV episodes, collections and other films as the movie | Open |
| #613 | P1 | Title matching rejects correct releases for many common titles | Open |
| #614 | P1 | CAM and telesync releases are not recognised and can be grabbed permanently | Open |

### 2.4. Scene mapping and aliases

Alternative titles and your own aliases first; TheXEM later.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #629 | P1 | No scene or TVDB numbering, and TVDB setting disagrees with the library | Partial (#786, #794, #797, #802). Left after batch 2.1: scene numbers, alternative titles and your own aliases. Use `Part of #629` until done |

### 2.5. Search behaviour

| Issue | Priority | Task | Status |
|---|---|---|---|
| #628 | P1 | Daily and anime series can never be grabbed automatically | Open |
| #607 | P2 | Manual episode search is ignored for unmonitored episodes | Open |
| #637 | P2 | Wanted interactive search is unfiltered and can grab anything for an episode | Open |
| #770 | P2 | Reject at grab a release which would split a multi-episode file | Open |

### 2.6. Indexer records

Can start at any time; small, and they unblock daily use.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #715 | P1 | GetIndexerByID always fails, so IRC grabs skip indexer login | Open |
| #716 | P1 | Indexer list query grows quadratically and hangs the Indexers page | Open |
| #725 | P2 | Indexers are referenced by name, which is neither unique nor stable | Open |
| #662 | P2 | Record every grab in indexer history and prune old history | Open |

### 2.7. Indexer limits and failures

| Issue | Priority | Task | Status |
|---|---|---|---|
| #641 | P1 | Enforce per-indexer rate limits and query/grab limits | Open |
| #642 | P1 | Back off and disable failing indexers and raise a health warning | Open |
| #644 | P1 | Treat challenge pages, login pages and unparsed responses as failures | Open |

### 2.8. Sessions, proxies and Cloudflare

| Issue | Priority | Task | Status |
|---|---|---|---|
| #643 | P1 | Cache tracker sessions instead of logging in on every search and grab | Open |
| #645 | P1 | Apply Cloudflare clearance and proxy to release downloads | Open |
| #660 | P2 | Carry proxy and user agent through interactive login | Open |
| #664 | P3 | Reuse or close proxy transports | Open |
| #659 | P2 | Send POST searches correctly when Cloudflare bypass is on | Open |

### 2.9. Search requests

| Issue | Priority | Task | Status |
|---|---|---|---|
| #646 | P1 | Search indexers in parallel with a per-indexer deadline | Open |
| #649 | P1 | Episode, season and movie searches do not send proper search criteria | Partial (#774 sends the series ids). Rest of the search criteria |

### 2.10. Cardigann engine

| Issue | Priority | Task | Status |
|---|---|---|---|
| #647 | P1 | Stop the Cardigann engine dropping rows, fields and whole result sets | Open |
| #651 | P2 | Fix template and filter incompatibilities that corrupt queries and links | Open |
| #661 | P2 | Parse the Cardigann catalog once instead of on every lookup | Open |
| #663 | P2 | Add automated per-definition and sidecar contract tests | Open |
| #648 | P1 | Provide definition updates, custom definitions and alternate site URLs | Open |

### 2.11. Torznab and Usenet

| Issue | Priority | Task | Status |
|---|---|---|---|
| #650 | P1 | Make the per-indexer Torznab feed usable by external apps | Open |
| #653 | P2 | Validate generic Torznab/Newznab indexers and parse feeds like upstream | Open |
| #654 | P2 | Block or implement usenet, which can be added but never downloaded | Open |

### 2.12. Solver and indexer secrets

| Issue | Priority | Task | Status |
|---|---|---|---|
| #655 | P2 | Bound solver concurrency and align its time budget with the Go client | Open |
| #656 | P2 | Restrict and authenticate the solver sidecar against SSRF | Open |
| #657 | P2 | Do not send tracker credentials or follow scraped links to arbitrary hosts | Open |
| #658 | P2 | Mask indexer API keys, passwords and cookies in API responses | Open |

### 2.13. Custom formats and quality

After the engine switch-over.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #615 | P1 | Custom formats and language rules are missing from the decision engine | Open |
| #745 | P2 | Settings pages for quality definitions and tags | Open |

### 2.14. RSS sync

| Issue | Priority | Task | Status |
|---|---|---|---|
| #598 | P1 | No RSS sync; the whole wanted list is searched on every indexer hourly | Blocked: needs Developer 1's grab service |

### 2.15. Add and edit

Build screens with Developer 3's shell.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #621 | P2 | Add Movie defaults to monitoring the whole collection and cannot search on add | Open |
| #743 | P2 | Add and edit parity for movies and series | Open |

### 2.16. Import lists and calendar

| Issue | Priority | Task | Status |
|---|---|---|---|
| #744 | P2 | Import lists for movies and series | Open |
| #622 | P2 | Calendar iCal feed and global manual import are missing | Open |

### 2.17. Library pages and data

| Issue | Priority | Task | Status |
|---|---|---|---|
| #706 | P2 | Series page spins forever on a non-numeric or slug URL | Open |
| #710 | P2 | Library pages download and render the whole library without virtualisation | Open |
| #727 | P3 | Two tag systems and ID arrays without referential integrity | Open |
| #746 | P3 | Metadata files (NFO and artwork) for library items | Open |

### 2.18. Music, then books

Only after every P0 and P1 in all three briefs is closed. Design first; a branch each.

| Issue | Priority | Task | Status |
|---|---|---|---|
| #749 | P3 | Music library (Lidarr) | Open |
| #750 | P3 | Books library (Readarr behaviour, Hardcover metadata) | Open |

## Review modules you close

Close each when all its sub-issues are closed and its comparison table has no open gap.

| Issue | Priority | Module |
|---|---|---|
| #609 | P0 | Review: Movies library (Radarr parity) |
| #623 | P0 | Review: Series library (Sonarr parity) |
| #640 | P1 | Review: Indexers (Prowlarr parity) |

## Start your session with

> I am Developer 2. Read CLAUDE.md, docs/team/README.md, docs/team/developer-2-decisions.md and docs/design/decision-engine.md.
> Then take my next unblocked batch: assign its issues to me, work in one new worktree and branch, one commit per
> issue with tests first, and open one pull request into dev which closes them all.
