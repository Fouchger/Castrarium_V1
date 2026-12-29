# Design: decision engine

Status: **agreed** (28 December 2026) · Issue: [#728](https://github.com/Fouchger/Castrarium/issues/728) · Companion: [download pipeline](download-pipeline.md)

Amended by [#777](https://github.com/Fouchger/Castrarium/issues/777) (proposed until merged): the changes are listed in
[the design index](README.md#changes-to-the-agreed-designs).

It answers one question: **given these releases, which may be grabbed for this title, in what order, and why not
the others?** The same code judges finished files at import.

## 1. Principle: port, do not reinvent

The current matching is a few regular expressions written for Castrarium. It accepts other films and other series
(#612, #624), rejects correct releases (#613) and misreads season and episode numbers (#625). Radarr and Sonarr
have solved these with years of bug reports, recorded as test cases.

So: port their parser and matching, **bring their test cases first**, and call it done when they pass. Both are
GPL-3.0, as Castrarium is. Each ported file names its upstream file and commit, and the `NOTICE.md` files are
updated.

| Upstream | Commit studied |
|---|---|
| Sonarr | `f8e9c8e` |
| Radarr | `1652275` |

Music and books use the same stages, `Rule` interface and explanations. Their parsers (ported from Lidarr and
Readarr), matching and rules are in [music.md](music.md) and [books.md](books.md).

## 2. Stages

```mermaid
flowchart LR
  A[release name<br/>+ indexer facts] --> B[parse] --> C[match to library] --> D[rules] --> E[order] --> F[grab, delay, or reject with reasons]
```

Each stage is a pure function over its inputs. No database or network access inside them: a `Snapshot` (profiles,
current files, active downloads, blocklist, history, free space) is loaded once and passed in. This makes every
decision reproducible in a test.

## 3. Parser (`internal/core/release`)

```go
type Parsed struct {
    ReleaseTitle     string     // the whole name, as given
    Title            string     // as written
    Titles           []string   // candidate titles, including alternates
    TitleWithoutYear string
    Year, TmdbID     int
    ImdbID           string
    Seasons, Episodes, AbsoluteEpisodes []int
    SpecialAbsoluteEpisodes []float64 // anime specials such as 5.5
    AirDate          string     // daily shows
    DailyPart, SeasonPart int
    FullSeason, PartialSeason, MultiSeason, Special, SeasonExtra, SeasonTitle, SplitEpisode bool
    ReleaseType      ReleaseType // single, multi, season pack, multi-season pack
    Quality          Quality    // source, resolution, modifier, revision, how each was detected
    Languages        []Language
    ReleaseGroup, Edition, Hash, HardcodedSubs string
}
type Subtitle struct {       // what a subtitle file name says
    Title, RawTitle  string
    Language         Language
    Tags             []string
}
func ParseMovie(name string) (Parsed, bool)
func ParseSeries(name string) (Parsed, bool)
```

Ported from `Parser.cs`, `QualityParser.cs`, `LanguageParser.cs` and `ReleaseGroupParser.cs`, keeping the order of
the expressions, which matters.

**Regular expression library.** Go's `regexp` has no lookahead, lookbehind or backreferences. Sonarr's parser uses
about 80 lookbehinds, 100 lookaheads and repeated captures. Rewriting them would be reinventing. Use
[`github.com/dlclark/regexp2`](https://github.com/dlclark/regexp2) (MIT), a port of the .NET engine, with a match
timeout on every expression, because it can backtrack without limit. Release names are cut to a maximum length
before parsing.

## 4. Test cases first

A script in `tools/fixtures` turns Sonarr's and Radarr's parser tests into JSON under
`internal/core/release/testdata`, recording the upstream file and commit. The two parser test folders hold about
2,800 `[TestCase]` lines.

Reading those lines alone is not enough: many expected values are written in the body of the test method, and some
cases come from `TestCaseSource`. So the script holds a mapping for each test method from its arguments and body to
expected fields. It **fails** on any method or source it has no mapping for, and reports the case count per fixture,
so a case can never pass by having no expectation. The rules get their own gate, from upstream's decision engine
tests.

The gate for step 2 of the migration:

- every extracted case passes, **or** is listed in `skip.json` with a reason (language or feature not supported);
- the skip list may only shrink;
- every parsing or matching bug found later adds a case before the fix.

## 5. Matching (`internal/core/decision`)

In order, stopping at the first that answers:

1. **Indexer ids** (tmdb, imdb, tvdb) when the release carries them.
2. **Scene mapping**: an alias with its season offset.
3. **Clean title** (upstream's title cleaning, which handles accents, apostrophes, `&`/`and` and articles),
   against title, original and alternative titles.
4. **Year**, required to tell same-named titles apart.
5. More than one title matches: **reject as ambiguous**. Never pick one.

For a targeted search, Sonarr's search rules then apply: right series, right season, the requested episode.
Interactive search may override a rejection, after showing the reason.

A movie search rejects anything that parses as episodes. A season pack maps to every episode of that season that
it covers, and is judged against all of them.

### Series numbering (decision D2)

Release names follow TVDB and scene numbering. Castrarium's library uses TMDB numbering, so season requests and
episodes can point at the wrong thing (#629, #684).

| Option | Effect |
|---|---|
| **A. TVDB numbering for series** (chosen) | Matches releases, Sonarr and Seerr. Needs a TVDB API key and a one-time remap of existing series. TMDB stays for discovery and artwork. |
| B. Keep TMDB, store a mapping | No remap, but a mapping table to build and maintain, with gaps for anime and long-running shows. |

With either option each episode stores season and episode, **absolute number**, air date, and scene numbers, so
daily and anime releases can match (#628). The series type (standard, daily, anime) chooses which is used. Sonarr's other episode orders are stored beside the
aired numbering, never in place of it ([series.md](series.md)).

The remap is its own migration step (step 3 of the pipeline design). It updates episode rows **in place**, so
files, history and monitoring survive, stores the series' tvdbId and imdbId (#636), and lists any episode it could
not map for the user to resolve. It never deletes and recreates rows.

Sonarr gets scene mappings from its own service, which Castrarium should not depend on. Start with alternative
titles from the metadata provider plus user-editable aliases; evaluate TheXEM and the public anime lists later.

## 6. Rules

One interface, one file per rule, each naming its upstream file:

```go
type Rule interface {
    Check(Snapshot, Candidate) *Rejection   // nil: passes
}
type Rejection struct{ Reason string; Temporary bool }
```

A temporary rejection becomes a pending release; a permanent one is shown with its reason.

### Grab rules

| Rule | Modes | Today |
|---|---|---|
| Protocol and indexer enabled, tags | all | partial |
| Quality allowed, size limits, maximum size | all | present |
| Upgrade allowed, cutoff, better than file, better than queue | all | present, per item only |
| Season packs and multi-episode: judged against every covered episode; multi-season rejected | series | missing |
| Required and ignored words | all | present |
| Custom format minimum score | all | missing (#615) |
| Language | all | missing (#615) |
| CAM, telesync, raw disc, sample, hardcoded subtitles | all | raw disc and sample only (#614) |
| Minimum seeders, unknown seeders rejected | all | present; keep Castrarium's stricter rule |
| Blocklist, already imported | all | movies only for blocklist |
| Free space | all | present |
| Monitored, minimum availability, air date | RSS, automatic | partial |
| Delay profile (temporary), proper and repack | RSS, automatic | delay rejects instead of holding |
| Seed goal and required indexer flags | all | missing |

Rules run on the whole release list from every source: search, RSS, interactive and push. Today each path has its
own copy.

### Import rules

Applied to each file of a finished download, from upstream's `EpisodeImport/Specifications` and
`MovieImport/Specifications`: allowed extension; not a sample; not still unpacking; matches what was grabbed;
matches the folder; same or expected episodes; upgrade over the current file; quality not lower than grabbed
without review; has an audio track; enough free space; not already imported. A failed rule blocks that file with
its reason; it never silently skips.

## 7. Ordering

Castrarium deliberately differs from upstream (#527): **best quality, then most seeders across all indexers, never
a dead torrent.** Keep it, and add custom formats where upstream has them:

1. Matched before unmatched
2. Quality rank in the profile, then REAL and PROPER
3. Custom format score
4. Preferred protocol
5. Exact seeders, then leechers
6. Indexer priority, then, for movies when `preferIndexerFlags` is on (off by default), indexer flags as Radarr
   scores them ([profiles.md](profiles.md))
7. Season pack preferred when searching a season
8. Closeness to preferred size

Then take approved releases in order, skipping any that overlap one already taken.

## 8. Explaining decisions

Every decision keeps its parsed release, matched items, rule results and position. Interactive search shows them,
as Radarr does. Automatic runs log a one-line summary per title, so "why was this grabbed?" and "why not?" can be
answered without guessing.

## 9. Getting there

The steps are those of the [pipeline design](download-pipeline.md), section 8.

1. **Step 2:** extract fixtures; port the parser until the gate passes. No behaviour changes.
2. **Step 3:** series numbering.
3. **Step 4:** port matching and rules, run them beside the current engine, log and review the differences, then
   switch over and delete `autosearch`'s matching and `models/quality.go` parsing. Stored quality names keep their
   current values.
4. **Afterwards:** custom formats and languages: model and rules first, then the settings pages from upstream.

## 10. Decisions (accepted 28 December 2026)

| # | Question | Decision |
|---|---|---|
| D2 | TVDB or TMDB numbering for series? | TVDB (section 5) |
| D5 | Add the `regexp2` dependency? | Yes (section 3) |
| D6 | Include custom formats now or after the switch-over? | After. The rule interface already allows for them. |
