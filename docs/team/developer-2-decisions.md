# Developer 2: decisions, libraries and indexers

You make sure the right release is chosen, indexers return it, and the movie, series, music and book libraries behave like their source applications.

Read first: [team rules and coverage](README.md), [target architecture](../design/target-architecture.md), [decision engine design](../design/decision-engine.md).

**You own:** `internal/core/{release,decision,music,books}`, `internal/{autosearch,cardigann,indexers,indexerproxy,cfsolver,models,naming,mediainfo}`, `cfsolver-py/`, `tools/fixtures`; indexer, profile, library and interactive search screens.
**You do not own:** grab, tracking and import (Developer 1); compose, CI, auth and the frontend shell (Developer 3).

## Every issue is done when

- its acceptance criteria are met and a test proves it;
- behaviour matches the source application that owns it, and source URLs work;
- ported files name their upstream file and commit, with a `NOTICE.md` row;
- the wiki and `docs/` describe what changed;
- CI passes, Fouchger approves, the board is up to date.

## Your work, in order

Work top to bottom. Within a phase take P0, then P1, P2, P3. If an issue is blocked, say why on it and take the next.

### Phase A: test cases, then the parser (step 2)

Also agree with Developer 1 the types passed to the grab service. Done when every upstream case passes or is in `skip.json` with a reason.

| Issue | Priority | Task |
|---|---|---|
| #733 | P0 | Step 2: upstream parser test cases, then the release parser |
| #753 | P0 | Step 2b: port the release parser from Sonarr and Radarr |

### Phase B: series identity (step 3)

TVDB numbering. Developer 1 reviews the episode-row changes. Done when every episode is mapped or reported, with files and history kept.

| Issue | Priority | Task |
|---|---|---|
| #629 | P1 | No scene or TVDB numbering, and TVDB setting disagrees with the library |
| #636 | P2 | Series tvdbId and imdbId are never stored, leaving naming tokens empty |
| #684 | P1 | Season requests use TVDB numbering while the library uses TMDB numbering |
| #721 | P2 | Series refresh never removes episodes deleted or renumbered upstream |

### Phase C: matching and rules (step 4)

Run beside the old engine, review differences, switch over, delete the old matching. Custom formats (#615) come last.

| Issue | Priority | Task |
|---|---|---|
| #607 | P2 | Manual episode search is ignored for unmonitored episodes |
| #612 | P0 | Release matching accepts TV episodes, collections and other films as the movie |
| #613 | P1 | Title matching rejects correct releases for many common titles |
| #614 | P1 | CAM and telesync releases are not recognised and can be grabbed permanently |
| #624 | P0 | Series matching accepts releases of a different series |
| #625 | P0 | Season and episode parsing misreads releases and can grab the wrong content |
| #628 | P1 | Daily and anime series can never be grabbed automatically |
| #635 | P2 | Existing files without quality tags are treated as Unknown and replaced |
| #637 | P2 | Wanted interactive search is unfiltered and can grab anything for an episode |
| #615 | P1 | Custom formats and language rules are missing from the decision engine |

### Phase D: indexers and the solver

Can run beside phases B and C.

| Issue | Priority | Task |
|---|---|---|
| #641 | P1 | Enforce per-indexer rate limits and query/grab limits |
| #642 | P1 | Back off and disable failing indexers and raise a health warning |
| #643 | P1 | Cache tracker sessions instead of logging in on every search and grab |
| #644 | P1 | Treat challenge pages, login pages and unparsed responses as failures |
| #645 | P1 | Apply Cloudflare clearance and proxy to release downloads |
| #646 | P1 | Search indexers in parallel with a per-indexer deadline |
| #647 | P1 | Stop the Cardigann engine dropping rows, fields and whole result sets |
| #648 | P1 | Provide definition updates, custom definitions and alternate site URLs |
| #649 | P1 | Episode, season and movie searches do not send proper search criteria |
| #650 | P1 | Make the per-indexer Torznab feed usable by external apps |
| #715 | P1 | GetIndexerByID always fails, so IRC grabs skip indexer login |
| #716 | P1 | Indexer list query grows quadratically and hangs the Indexers page |
| #651 | P2 | Fix template and filter incompatibilities that corrupt queries and links |
| #653 | P2 | Validate generic Torznab/Newznab indexers and parse feeds like upstream |
| #654 | P2 | Block or implement usenet, which can be added but never downloaded |
| #655 | P2 | Bound solver concurrency and align its time budget with the Go client |
| #656 | P2 | Restrict and authenticate the solver sidecar against SSRF |
| #657 | P2 | Do not send tracker credentials or follow scraped links to arbitrary hosts |
| #658 | P2 | Mask indexer API keys, passwords and cookies in API responses |
| #659 | P2 | Send POST searches correctly when Cloudflare bypass is on |
| #660 | P2 | Carry proxy and user agent through interactive login |
| #661 | P2 | Parse the Cardigann catalog once instead of on every lookup |
| #662 | P2 | Record every grab in indexer history and prune old history |
| #663 | P2 | Add automated per-definition and sidecar contract tests |
| #664 | P3 | Reuse or close proxy transports |
| #725 | P2 | Indexers are referenced by name, which is neither unique nor stable |

### Phase E: RSS sync (step 8)

Needs Developer 1's phase C. Done when a new release is grabbed without a search.

| Issue | Priority | Task |
|---|---|---|
| #598 | P1 | No RSS sync; the whole wanted list is searched on every indexer hourly |

### Phase F: library parity (Radarr and Sonarr)

Build screens with Developer 3's shell once it is merged.

| Issue | Priority | Task |
|---|---|---|
| #621 | P2 | Add Movie defaults to monitoring the whole collection and cannot search on add |
| #622 | P2 | Calendar iCal feed and global manual import are missing |
| #630 | P1 | Add Series from the library files shows into the first folder of any type |
| #631 | P1 | Deleting a series with files can remove folders shared with other series |
| #743 | P2 | Add and edit parity for movies and series |
| #744 | P2 | Import lists for movies and series |
| #745 | P2 | Settings pages for quality definitions and tags |
| #746 | P3 | Metadata files (NFO and artwork) for library items |
| #727 | P3 | Two tag systems and ID arrays without referential integrity |
| #706 | P2 | Series page spins forever on a non-numeric or slug URL |
| #710 | P2 | Library pages download and render the whole library without virtualisation |

### Phase G: music, then books

Only after every P0 and P1 in all three briefs is closed. Design first.

| Issue | Priority | Task |
|---|---|---|
| #749 | P3 | Music library (Lidarr) |
| #750 | P3 | Books library (Readarr behaviour, Hardcover metadata) |

## Review modules you close

Close each when all its sub-issues are closed and its comparison table has no open gap.

| Issue | Priority | Module |
|---|---|---|
| #609 | P0 | Review: Movies library (Radarr parity) |
| #623 | P0 | Review: Series library (Sonarr parity) |
| #640 | P1 | Review: Indexers (Prowlarr parity) |

## Start your session with

> I am Developer 2. Read CLAUDE.md, docs/team/README.md, docs/team/developer-2-decisions.md and docs/design/decision-engine.md.
> Then take my next unblocked issue: assign it to me, work in a new worktree and branch, write the tests first,
> and open a pull request into dev.
