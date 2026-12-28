# Parser test cases

Extracts Sonarr's and Radarr's parser tests into `internal/core/release/testdata`
([decision engine design](../../docs/design/decision-engine.md), section 4). The JSON is committed, so you only run
this after changing the extractor or the pinned commits.

Check out each upstream at its commit, then run from the repository root:

```sh
git init Sonarr && cd Sonarr
git fetch --depth 1 https://github.com/Sonarr/Sonarr.git f8e9c8e6c363f4d8a225332f772afcff858f1109
git checkout FETCH_HEAD    # must leave HEAD detached
```

```sh
go run ./tools/fixtures -sonarr <Sonarr folder> -radarr <Radarr folder>
```

Radarr's commit is `165227518482f001ed3a18c86175e2a12072b9cb`.

## How it works

`mapping.txt` names every upstream test method and either the parser call it tests or why it is excluded. Expected
values come from the method's own assertions. The run fails on an unmapped method, an assertion it does not
understand, or a test argument that no expectation uses. An `ignore=` option in the mapping marks an argument that
upstream passes but never asserts.

`testdata/manifest.json` counts the `[TestCase]` lines, extracted cases and exclusions for every upstream file.

## Reading the cases

Each case has an `input` and an `expect` object. Some fields need more than a direct comparison:

| Field | Meaning |
|---|---|
| `rejected` | The parser returns nothing |
| `cleanTitleOf` | Clean both this and the parsed title with the upstream title cleaning, then compare |
| `firstEpisode`, `episodeCount` | The first episode number, and how many there are |
| `singleEpisodeOrZero` | The only episode number, or 0 when there is none |
| `languagesContain` | These languages are among those parsed; `languages` means exactly these |
| `inputOffsetDays` | Replace `{year}`, `{month}`, `{day}` with today plus this many days |

Paths are written as upstream writes them, with Windows separators.

## Parser expressions

`-regex internal/core/release` also writes `sonarr_regex.go` and `radarr_regex.go`: upstream's expressions,
verbatim and in upstream's order. Never edit them by hand.

A case with `via` is read off a whole parse (`series`, `movie` or `movieFolder`), as the upstream test does.
