# AGENTS.md

Guidance for any AI coding agent (Claude, Codex, etc.) and human contributors working in this
repository. Read this before writing code here.

## What Castrarium is

Castrarium is a single Go service that replaces the need to run a separate Radarr, Sonarr,
Lidarr, Prowlarr, Bazarr, Overseerr/Jellyseerr/Seerr and autobrr instance. One codebase, one
module, one database, one UI, covering:

- **Indexer management** (Prowlarr-equivalent) — Torznab/Newznab indexer config, search
  aggregation.
- **Movie library management** (Radarr-equivalent).
- **TV series library management** (Sonarr-equivalent).
- **Music library management** (Lidarr-equivalent).
- **Subtitle management** (Bazarr-equivalent).
- **Media request portal** (Overseerr/Jellyseerr/Seerr-equivalent) — the user-facing "please get
  this" front end that queues into the domains above.
- **Real-time announce automation** (autobrr-equivalent) — reacts to IRC announce/RSS feeds from
  trackers the instant a release posts, matches it against user-defined filters, and pushes
  straight to a download client or another domain above — materially faster than the RSS-polling
  approach the domains above use on their own.
- **Download orchestration** — integrates with an externally-run **qBittorrent** container for
  the actual downloading, and with an externally-run **Gluetun** container for VPN routing.
  Castrarium can also generate/manage the `docker-compose` config for both, but never copies or
  modifies their source or images.

Stack: **Go**, **PostgreSQL** (primary datastore), **Redis** (caching, job queues, rate limiting,
pub/sub for live UI updates).

### One main binary, plus an optional worker process where that genuinely fits better

The default is still one binary (`cmd/castrarium`) serving the API and the web UI, with
`internal/jobs` handling anything periodic (RSS sweeps, library scans, queue processing) as a
scheduled task inside that same process — that covers the overwhelming majority of background
work, and is still where new background work should go by default.

A second, additional binary (`cmd/<name>`) and its own `deploy/docker/docker-compose.yml`
service — built from this same repository and module, never a separate project — is justified
only when a component is a genuinely long-lived, stateful connection that wants its own process
lifecycle: independent restart/backoff, surviving an API-server redeploy without dropping its own
session. The clearest example is autobrr's IRC announce listener (reserved domain:
`internal/autobrr/`) — an always-open IRC connection has nothing in common with a periodic sweep,
and bolting it onto the API binary as a goroutine would mean an API restart silently drops it.
See [`docs/adr/0004-optional-worker-processes.md`](docs/adr/0004-optional-worker-processes.md) for
the full reasoning. This is an exception, not a new default: before adding a worker binary for
anything else, check whether `internal/jobs`'s existing scheduler already covers it.

## License and attribution — read this before porting any code

Castrarium is licensed under **GPL-3.0** (see [`LICENSE`](LICENSE)). The project intentionally
plans to port/translate logic from several upstream applications into Go rather than reinventing
it from scratch. That is allowed, but it comes with non-negotiable obligations, and the rules
below are written to be followed mechanically — by an AI agent as much as a human.

### 0. Know the upstream license before you port anything

- Radarr, Sonarr, Lidarr, Prowlarr, Bazarr → **GPL-3.0**. Porting their code into Castrarium is
  fine; Castrarium's own license is already GPL-3.0, so this is a straightforward compatible
  derivative work.
- Overseerr / Jellyseerr / Seerr → **MIT**. Porting is fine; MIT is permissive and
  GPL-compatible, but the original MIT copyright/permission notice must be preserved for the
  ported portion.
- autobrr → **GPL-2.0-or-later** (confirmed via its own per-file SPDX headers, e.g.
  `internal/announce/announce.go`: `SPDX-License-Identifier: GPL-2.0-or-later` — not inferred from
  the repo's top-level `LICENSE` file alone). Porting is fine; GPL-2.0-or-later is exactly the
  case GPL-3.0 is designed to absorb, no interpretation required.
- qBittorrent, Gluetun → **do not port their code at all.** We only run their official Docker
  images and talk to the APIs/config surfaces they publish. Never vendor, copy, or adapt their
  source.
- If a feature needs logic from a project not listed in [`NOTICE.md`](NOTICE.md), stop and ask
  the user before porting anything from it — its license may not be compatible, and the
  attribution ledger needs a new entry either way.

### 1. What counts as "porting" and needs the header + ledger update

Trigger attribution when you:
- translate a specific function, algorithm, or data structure line-by-line or near line-by-line
  from upstream source into Go;
- copy a non-trivial constant table, regex set, scoring formula, parser grammar, or similar
  "knowledge artifact" from upstream (e.g. a quality-ranking table, a provider-scoring weight set,
  a release-parsing regex list);
- copy UI/branding assets (icons, copy/strings, CSS) from an upstream project's web client.

Do **not** trigger it for:
- code you designed independently that happens to solve the same problem the same general way
  (e.g. "fetch indexer capabilities over HTTP" is not anyone's IP);
- the general existence of a feature — only the literal content copied/translated needs
  attribution, not the idea that the feature exists at all.

If genuinely unsure, add the header. A missed attribution is the real risk here, not an
over-cautious one.

### 2. Verify the source before you cite it — this is the step AI agents must not skip

Never write a header citing an upstream file path or commit you have not actually opened and
read in this session. A plausible-looking file path or commit SHA produced from training-data
recall rather than an actual read is a **fabricated attribution** — worse than no header, because
it makes a false factual claim about provenance that someone may later rely on. Concretely:

1. Fetch/open the real upstream repository at a specific tag or commit (GitHub tools, not memory).
2. Read the actual file(s) you intend to port.
3. Record what you actually read: repo URL, file path, and the exact commit SHA or release tag.
4. Only then write the header, using those exact values.

If you cannot access or verify the exact upstream source in this session, say so instead of
guessing. Either ask the user to supply the file, or write the header without a false specific
citation — e.g. "adapted from `<Project>`'s general approach; no single verified source file" —
and say in your response to the user that the citation is unverified.

### 3. Attribution header

Immediately after the Go package clause, before any other code, add:

```go
// Ported from <Project> (<upstream URL>), file <path/in/upstream/repo>,
// commit/tag <exact sha or tag you actually read>. Originally licensed under <SPDX license id>.
// Ported/modified on <YYYY-MM-DD>. See /THIRD_PARTY_LICENSES/<project>/NOTICE.md.
//
// Modifications: <one line on what changed going from the original to this Go port —
// e.g. "translated from C# to Go; adapted to Castrarium's quality.Profile type">.
```

The "Ported/modified on" date is required by GPL-3.0 §5(a) ("the work must carry prominent
notices stating that you modified it, and giving a relevant date") for anything derived from the
GPL-3.0 projects, and is kept for the MIT ones too for consistency.

### 4. Update the ledger in the same change — with a full provenance record

Adding the file path to the "Files containing ported/adapted code" list is the minimum; for
anything non-trivial, record a full provenance entry in the matching
`THIRD_PARTY_LICENSES/<project>/NOTICE.md`, in the **same commit** as the ported code, never as a
follow-up:

- the Castrarium file/section that contains the ported material;
- the source repository and the exact pinned revision (commit SHA or tag) you read;
- the exact source path or permalink;
- the applicable license and copyright holder;
- the nature and extent of reuse (translated verbatim, adapted algorithm, copied table, etc.);
- what was modified going from the original to the Go port;
- any notices the license requires you to preserve;
- who reviewed it.

A PR that ports code without this record is incomplete. Don't assume the upstream repository's
top-level `LICENSE` covers everything in it — a repository-level license does not establish the
terms for every dependency, generated artifact, provider definition, bundled image, font, logo,
or other asset it ships. Check the specific file or asset you're porting for its own notice before
assuming the repo-level license applies to it.

### 5. Never misrepresent provenance in either direction

Never claim code is original when it's a port, and never attach a port header to code that was
actually designed fresh — the header is a factual record, not boilerplate. Independently designed
Go code (the common case for plumbing, HTTP handlers, DB access, etc.) gets no header at all.

### 6. Docker images are used unmodified

`deploy/docker/` may generate compose files and env config for qBittorrent and Gluetun, but must
never build a custom image derived from theirs or embed their binaries in Castrarium's own image.

### 7. Obligations when distributing Castrarium itself

Porting GPL-3.0/MIT code into Castrarium makes Castrarium's own source a GPL-3.0 derivative work,
which means GPL-3.0's *conveying* obligations apply the moment Castrarium is distributed (a
GitHub Release binary, a published Docker image, etc.), independent of whether any given build
happens to contain ported code:

- `LICENSE`, `NOTICE.md`, and `THIRD_PARTY_LICENSES/` must ship with the distributed
  binary/image (baked into the image filesystem or the release artifact), not left behind in the
  source repo only.
- Corresponding source for that exact build must be available — a public repo at the matching
  tag/commit satisfies this.
- No additional restriction may be placed on recipients beyond GPL-3.0's own terms.

Release/CI tooling that builds or publishes a Castrarium image or binary must not strip
`LICENSE`, `NOTICE.md`, or `THIRD_PARTY_LICENSES/` from it.

Before any external release, complete a license review of the repository and its dependencies,
produce a machine-readable software bill of materials (SBOM) and the human-readable third-party
notices it implies, verify every source/license delivery obligation above is actually met by the
release artifact (not just by the source repo), and review any interactive legal notice the
running application itself needs to display. Do not package material whose provenance/license is
unresolved — clear it, replace it with independently authored material, or remove it first, and
record the decision (and any approved exception) in the relevant issue/PR.

### 8. Trademarks and branding are a separate question from license permission

A license (GPL-3.0 or MIT) grants rights to code. It grants **no** right to an upstream project's
name, logo, or branding. Castrarium's own UI, documentation, and marketing must not imply
affiliation with or endorsement by Radarr, Sonarr, Lidarr, Prowlarr, Bazarr, Overseerr,
Jellyseerr, Seerr, qBittorrent, or Gluetun. Describing a domain as "Radarr-equivalent" in internal
docs/NOTICE is fine (that's what this file and `NOTICE.md` do); using their logo, name, or
claiming to be an official fork/successor is not, and needs the user's explicit sign-off if it's
ever considered.

See [`THIRD_PARTY_LICENSES/README.md`](THIRD_PARTY_LICENSES/README.md) for the full table and the
canonical license texts.

## Repository layout

```
cmd/castrarium/        Entry point — the main binary, wires everything in internal/ together,
                       serves the API and the web UI. The default; see "What Castrarium is" above
                       for when an additional cmd/<name> worker binary is actually justified.
internal/
  app/                 Bootstrap/dependency wiring.
  config/              Configuration loading (env, file, defaults).
  server/              HTTP server setup, routing, middleware.
  api/                 REST API handlers + OpenAPI spec, consumed by web/.
  auth/                Authentication/session/API-key handling.
  db/                  Postgres access layer, migrations.
  cache/               Redis client, caching helpers, queues, pub/sub.
  jobs/                 Background workers / scheduler (periodic indexer search, RSS, etc.).
  events/              Internal event bus feeding live UI updates (via Redis pub/sub).
  indexers/            Prowlarr-equivalent: Torznab/Newznab clients, indexer CRUD, search fan-out.
  downloadclients/     Download client integrations.
    qbittorrent/       qBittorrent WebUI API client — talks to the external container only.
    sabnzbd/           Optional Usenet client integration.
  vpn/
    gluetun/           Gluetun control-server API client + compose/env generation.
  movies/              Radarr-equivalent domain: movie library, quality profiles, grabbing.
  series/              Sonarr-equivalent domain: series/season/episode tracking.
  music/               Lidarr-equivalent domain: artist/album tracking.
  subtitles/           Bazarr-equivalent domain: subtitle provider search/scoring/sync.
  requests/            Overseerr/Jellyseerr/Seerr-equivalent domain: user request workflow.
  autobrr/             autobrr-equivalent domain: IRC/RSS announce monitoring, filter matching,
                       real-time push to a download client or another domain above. Scope reserved
                       by #240; not yet implemented — see internal/autobrr/README.md.
  metadata/            External metadata providers (TMDB, TVDB, MusicBrainz, etc.).
  quality/             Quality profiles, release scoring — shared across movies/series/music.
  parser/              Release-name parsing — shared across movies/series/music/indexers.
  notifications/       Outbound notification providers (Discord, Telegram, webhooks, etc.).
  mediainfo/           Local media file probing (ffprobe wrapper, etc.).
web/                   Frontend SPA (single unified UI for every domain above).
deploy/
  docker/              Dockerfile + docker-compose.yml (Castrarium, Postgres, Redis, Gluetun,
                       qBittorrent as unmodified upstream images).
docs/                  Architecture notes, ADRs, API docs.
scripts/               Dev/build/release scripts.
test/                  Integration tests, shared test fixtures.
THIRD_PARTY_LICENSES/  Attribution ledger — see above.
```

Each domain under `internal/` should depend on `quality/`, `parser/`, `metadata/`, `indexers/`,
and `downloadclients/` as shared services, not duplicate that logic per-domain — one of the
points of a unified app over five separate ones is collapsing the duplicated release-parsing/
quality-scoring/indexer-client code that exists across the real Radarr/Sonarr/Lidarr today.

## Branching and release strategy

Full policy: [`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md). The
short version, binding on every contributor and agent:

- `main` is production only. `dev` is the consolidated development branch. Every piece of work
  happens on its own `feature/<slug>` / `fix/<slug>` / `chore/<slug>` branch cut from `dev`.
- **Every piece of work happens in its own git worktree, not just its own branch.** Multiple
  contributors and AI agent sessions routinely work in this repository at the same time; a
  correctly-named branch alone does not stop one of them from switching the single shared
  checkout out from under another one mid-work (observed directly, repeatedly). A separate
  worktree — a genuinely separate working directory for the same repo (`git worktree add`) —
  does. Work directly in the shared primary checkout only when you are certain nothing else is
  using it.
- **Never commit or push directly to `dev` or `main`.** Always branch from `dev`, open a pull
  request back into `dev`, and stop there.
- **Never merge your own pull request, and never merge anyone else's.** Only the administrator
  (currently Fouchger) merges into `dev` and `main`. This applies to AI agents exactly as it does
  to humans — open the PR, describe what's in it and what you verified, and wait. Don't ask to be
  trusted to merge "just this once," and don't treat an earlier approval to do other work as
  approval to merge.
- `release/x.y` and `hotfix/x.y.z` branches exist for stabilizing and patching production — see
  the full doc before cutting one.

## Work tracking and task breakdown

Full policy: [`docs/project-board.md`](docs/project-board.md). The short version:

- Every piece of development work is a GitHub Issue tracked on the
  [Castrarium project board](https://github.com/users/Fouchger/projects/8), **before** work
  starts — no untracked branches or "quick fixes." If the work isn't on the board yet, the first
  step is filing the issue (with Phase, Priority, and a Castrarium ID), not writing code.
- Assign yourself to the issue before you start, and before moving it to "In Progress."
- The board's `Status` field (`Todo` / `In Progress` / `Blocked` / `Done`) is mostly automated —
  it updates itself when you open a PR referencing the issue and when that PR merges. The one
  thing you set by hand is **`Blocked`**: do it the moment you're actually stuck, with a comment
  on the issue explaining what it's waiting on. Don't confuse this with the separate `Roadmap
  Status` field, which the administrator maintains for phase-level planning, not day-to-day
  execution.
- Reference the issue in your PR (`Closes #123`, or `Part of #123` for a partial step) so the
  board's automation actually fires, and so the PR is linked for anyone reading the issue later.
- Record owner, dependencies, acceptance criteria, and blockers on the issue; link the PR and its
  verification evidence before calling anything done.
- Before work starts, and again whenever discovery or implementation reveals more work, break a
  work package into bounded, independently assignable, implementable, reviewable, and verifiable
  child tasks until each has one clear outcome. Each child should state its parent, owner,
  dependencies, source/design links, acceptance criteria, and required evidence — keep new scope
  visible rather than silently expanding or dropping it mid-task.
- When decomposing a feature/screen that has a known reference implementation, explicitly list
  every adjacent piece the reference has for it — detail views reached from a list, secondary
  sections/rows, empty/error states, settings that feed the screen — not just the obvious
  top-level page, so a correctly-built slice doesn't ship with a sibling gap next to it. See
  "Reference fidelity verification" below; this is not optional for that kind of work.
- When a task moves to in-progress, exactly one owner actively implements it; others may review or
  advise but shouldn't work the same task in parallel. If parallel work is genuinely needed, split
  it into non-overlapping child tasks with one owner each. Hand off ownership explicitly — record
  the current state and relevant branch/PR before the next person continues.
- Do not invent build, run, or test commands, and do not report a command as having passed when
  it wasn't actually run. This repository has no `go.mod`, build tooling, or CI yet — say so
  plainly rather than guessing at commands, and add the real ones here the moment a slice creates
  them.
- A work package isn't done because its PR merged. Its issue needs actual acceptance evidence —
  including the relevant failure/recovery path, not just the happy path, and, for anything with a
  known reference implementation, the fidelity evidence described below — before it's closed.

## Reference fidelity verification

This project got burned early by shipping screens and behavior that were structurally correct but
built from memory of what the reference app looks like, rather than from actually looking at it —
then having to redo the work once gaps surfaced in real use:
[`2ee41a6`](https://github.com/Fouchger/Castrarium/commit/2ee41a6) rebuilt the brand identity
because the first pass was "an invented theme" instead of the real one;
[`2d0fb45`](https://github.com/Fouchger/Castrarium/commit/2d0fb45) rebuilt Discover & Browse "to
actually match Seerr's real layout" because the first pass (#89) didn't; #122 added the admin
per-user detail page that #94 shipped without; #123 added the Discover rows that #89/#97 shipped
without. Each of those was extra work that a few minutes of looking at the real thing up front
would have avoided — rework like this is the actual time sink, not the extra minute spent
checking. The following is mandatory, not optional, for anything that recreates known behavior
from Radarr/Sonarr/Lidarr/Prowlarr/Bazarr/Overseerr/Jellyseerr/Seerr, or from the prior
`Castrarium_dev` (V2) effort:

1. **Look before you build.** Before writing acceptance criteria or code for a screen, endpoint,
   or behavior that has a real precedent, actually open that precedent in this session — the live
   reference app, a screenshot of it, or the specific V2 source file — and note in the issue what
   you looked at (URL, file path, or screenshot). Writing acceptance criteria from recollection of
   "what Seerr roughly looks like" is exactly what produced the rebuilds above; it is not
   acceptable for anything the user will actually look at or click.
2. **Enumerate siblings when you slice.** Per the task-breakdown rule above: list every adjacent
   piece of the reference for that feature at decomposition time, not after the user notices one
   is missing. If you're deliberately deferring a piece the reference has, say so on the issue
   instead of silently omitting it — a stated, tracked gap is fine; a silent one is what we're
   trying to stop.
3. **Close with fidelity evidence, not just passing tests.** For any issue covered by this
   section, the acceptance evidence recorded on the issue must include a side-by-side note: what
   was compared against the reference, what matches, and what is intentionally different (and
   why). A PR description that only says "implements X" with no mention of what it was checked
   against does not meet this bar.
4. **Don't let velocity outrun verification.** It's fine to move fast through a backlog of
   well-scoped issues; it is not fine to open several broad screen/feature epics at once without
   fidelity-checking each against its reference before moving to the next — that's how structural
   gaps compound across many screens before anyone looks at the running app. Especially while
   there's still a lot of rewrite and integration ahead, finish and fidelity-check one broad epic
   before starting the next one, rather than racing ahead and patching gaps later.

This does not relax the license-porting rules above — looking at upstream behavior for fidelity is
not the same as copying its code, text, or assets, and the attribution rules in "License and
attribution" still apply if you copy anything, not just look at it.

## Engineering discipline

- Deliver complete, reviewable vertical slices with an observable success case *and* a
  failure/recovery case. A documented-but-not-yet-built feature is fine; a stub presented as
  working behavior is not.
- Validate input, provider responses, and file paths at their boundaries. Use parameterized
  queries for all Postgres access — no hand-built SQL from user input.
- Set timeouts on every external call (indexers, metadata providers, qBittorrent's API, Gluetun's
  control server) and paginate large scans. Make background jobs (`internal/jobs/`) idempotent and
  recoverable — a job that half-ran and crashed must be safe to run again.
- Check authorization at every sensitive action and enforce it server-side, never only in the UI.
  Never commit or log credentials, API keys, or tokens.
- Castrarium's VPN/download-client management (`internal/vpn/gluetun/`,
  `internal/downloadclients/qbittorrent/`) may only touch resources it owns; it must fail closed
  (no traffic when the VPN is down) rather than fail open, and must preserve existing
  downloads/configuration across its own updates.
- Add tests when behavior, contracts, migrations, recovery, or permissions change. For
  documentation, formatting, or other low-impact changes, use an appropriate (not artificial)
  verification step instead, and say in the PR what was actually run and what remains unverified.
- For any `web/` change, run the app and exercise the actual screen in a browser — type checks
  and unit tests verify code correctness, not that the screen matches what was asked for or its
  reference. If you can't run it in this session, say so plainly in the PR instead of reporting
  the task complete. See "Reference fidelity verification" above for screens/behavior with a known
  precedent.

## Go conventions

- Go modules, one module for the whole repo unless a real reason to split emerges.
- Standard `internal/` visibility boundary — nothing outside `cmd/castrarium` imports `internal/`
  from another module.
- Errors: wrap with context (`fmt.Errorf("...: %w", err)`), no silent swallowing.
- On a machine with `core.autocrlf=true` (common on Windows), `gofmt -l .` / `gofmt -w .` run
  repo-wide will flag every Go file after a fresh checkout, even ones you didn't touch -- that's
  line-ending churn, not a real formatting diff. Confirm with `git diff --stat` before committing;
  if an untouched file shows as modified with no actual content diff, `git checkout -- <file>` it
  back rather than committing a no-op change. Only format/stage the files your change actually
  touches.
- No premature interfaces — define an interface where a second implementation or a test double
  actually needs one (e.g. `downloadclients.Client` because qBittorrent and SABnzbd both implement
  it), not speculatively for every struct.
- Migrations live in `internal/db/migrations/`, forward-only, one file per change, reviewed like
  any other code — Postgres schema changes are not safe to improvise.
- Background jobs go through `internal/jobs/`; nothing talks to Redis or Postgres directly from a
  domain package without going through `cache/`/`db/`.

## Testing

- Unit tests next to the code they test (`_test.go`), table-driven where it fits.
- Integration tests that need Postgres/Redis live in `test/integration/` and are expected to run
  against real local instances (e.g. via `docker-compose`), not mocked databases.
- A ported file (see attribution rules above) should have tests that pin down the behavior being
  preserved from the original, not just happy-path coverage.

## Git and review

- Work on your own branch, PR into `dev`, never push to `dev`/`main` directly, never merge — see
  "Branching and release strategy" above. This is enforced by a GitHub ruleset, not just stated
  here, but follow it regardless of whether the enforcement would catch you.
- Small, reviewable commits scoped to one concern. A commit that ports code from an upstream
  project and a commit that wires it into a handler are two different commits; don't mix unrelated
  cleanup into a feature or bugfix change.
- Reference the relevant `THIRD_PARTY_LICENSES/<project>/NOTICE.md` update in the same commit as
  the ported code, never as a follow-up.
- Before staging, check `git status`/`git diff` for anything unexpected — preserve work that's
  already in the working tree rather than overwriting it.
- Use descriptive commit messages and PR descriptions: link the issue, explain the user-visible
  behavior and affected areas, list what was tested and the evidence for it, and call out any
  remaining decision or known limitation. Don't claim something is verified unless it actually was.

## Keeping the wiki current

Castrarium's GitHub wiki is the **end-user guide** — how to install, configure, and use
Castrarium — for someone running the finished app who has never heard of Radarr, Sonarr, or any
other upstream project. This is a different audience from everything in `docs/`, which is for
contributors and agents working on the code itself.

- Any user-visible change — a new screen, a new setting, a newly supported indexer or download
  client, a changed workflow — updates the relevant wiki page in the **same PR**, not as
  follow-up documentation debt.
- A milestone's epic (see [`docs/project-board.md`](docs/project-board.md)) is not `Done` while
  the user-facing behavior it delivered has no wiki page describing it.
- Write wiki content in Castrarium's own voice, describing Castrarium's own behavior. The
  "`<X>`-equivalent domain" framing used in `AGENTS.md`/`NOTICE.md` is for contributors
  understanding provenance — a user guide doesn't need Castrarium's internal lineage, and
  shouldn't assume the reader knows what Radarr or Overseerr are.
- Don't copy an upstream project's wiki text, screenshots, or docs wording, even loosely — write
  Castrarium's own, same reasoning as the code-porting rules above: it avoids attribution and
  license complications neither the user nor the wiki needs to carry.
- The wiki is its own git repository (`<repo>.wiki.git`), outside the `dev`/`main` branch
  protection covering the code — that doesn't make it exempt from care. Keep it accurate to what's
  actually shipped, not to what's planned or in progress.
