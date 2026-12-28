# Contributing to Castrarium

## Direction

The agreed design is [docs/design/target-architecture.md](docs/design/target-architecture.md), with the
[download pipeline](docs/design/download-pipeline.md) and [decision engine](docs/design/decision-engine.md) designs
under it (still proposed). Work that contradicts it needs a PR that changes the design first.

## Branching model

- `main` — production branch. Only ever updated by promoting `dev`. No other branch may be merged into `main`.
- `dev` — default branch and development integration branch. All feature/fix work merges here first.
- All development happens on a separate branch cut from `dev` (e.g. `feature/x`, `fix/y`), never committed to `dev` or `main` directly.

Flow: `feature/*` → PR into `dev` → PR from `dev` → `main`.

## Pull requests

- Every PR must target `dev` (or, for a release promotion, `main` from `dev` only).
- Every PR must be linked to at least one issue (e.g. `Closes #123` in the description). This is enforced by CI.
- @Fouchger is the sole administrator and must approve every PR before it can be merged.
- Feature PRs into `dev` use **squash and merge**; `dev` to `main` promotions use a merge commit.
- Run the tests in [test/README.md](test/README.md) first; CI runs the Go tests (without a database) and a web build; the database, API and UI tests run only locally.

## Issues and the project board

- Issues must be created with the **Task** issue form — blank issues are disabled. The form requires Phase, Priority, Compliance-sensitive, Roadmap Status, and Castrarium ID.
- New issues are added to the [project board](https://github.com/users/Fouchger/projects/11) by the board's built-in "Auto-add to project" workflow; a repo workflow then copies the form's answers into the matching board fields, so every item has all fields filled in from the moment it's created.
- A task must be assigned to a developer before its Status is moved to "In Progress". A scheduled check flags (comments + `needs-assignee` label) any item that's In Progress with no assignee — it's advisory, not a hard block.
- Keep issue fields (Status, Phase, Priority, Compliance-sensitive, Roadmap Status, Castrarium ID) up to date as work progresses.

## Wiki

- The repository [Wiki](../../wiki) is the source of truth for setup and workflow docs; design decisions live in [docs/design](docs/design/).
- Any change that affects workflow, architecture, or setup must update the relevant wiki page as part of the same PR (or immediately after merge).

## Docker

- The project builds and ships Docker images. `docker.yml` builds the image on every PR and pushes it to GHCR (`ghcr.io/fouchger/castrarium`) on pushes to `dev` (tag `dev`) and `main` (tag `latest`).

## License and porting policy

Castrarium is licensed GPL-3.0 (see [`LICENSE`](LICENSE)). Its codebase translates Seerr
(MIT, see [`THIRD_PARTY_LICENSES/seerr/NOTICE.md`](THIRD_PARTY_LICENSES/seerr/NOTICE.md)) —
permissive upstream code folds into a GPL-3.0 work without issue. If a future port brings in a
copyleft-licensed project, its obligations are inherited by the combined work; check compatibility
before porting from anything not already covered under [`THIRD_PARTY_LICENSES/`](THIRD_PARTY_LICENSES).

- A file that closely translates a specific upstream file should say so in its own doc comment
  (the existing convention: `// X mirrors upstream's Y`).
- A specific, individually-tracked port gets a dated row in the relevant project's
  `THIRD_PARTY_LICENSES/<project>/NOTICE.md`.
- qBittorrent and Gluetun are never ported from — only their official Docker images and published
  APIs are used.
