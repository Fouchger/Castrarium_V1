# Branching and release strategy

## Branches

- **`main`** — production only. Every commit on `main` is something that has been released.
  Nothing is ever pushed to `main` directly; it only moves forward by promoting a stabilized
  `release/x.y` branch, or, for urgent fixes, a `hotfix/x.y.z` branch.
- **`dev`** — the consolidated development branch. All finished work lands here first, via pull
  request. This is the default branch for day-to-day work and the default target for new PRs.
- **`feature/<issue#>-<slug>`, `fix/<issue#>-<slug>`, `chore/<issue#>-<slug>`** — one branch per
  piece of work, branched from `dev`, worked by a single developer (or agent) at a time. Nobody
  commits directly to `dev` or `main`. The issue number ties the branch back to its tracked issue
  on the [project board](https://github.com/users/Fouchger/projects/8) — see
  [`docs/project-board.md`](project-board.md); there is no untracked branch.
- **One git worktree per piece of work, not just one branch.** This repository is routinely
  worked on by several contributors and AI agent sessions at the same time, all sharing the same
  clone. A branch name alone only labels whose work is whose — it does nothing to stop one
  session from switching the single shared primary checkout to a *different* branch while
  another session is still mid-edit there, which has happened directly, more than once. The fix
  is `git worktree add <path> -b feature/<issue#>-<slug> dev` (or an equivalent from your own
  tooling) for every piece of work: a genuinely separate working directory, same repository, same
  `.git`, so two sessions never contend for one checkout. Work directly in the shared primary
  checkout only when you have confirmed nothing else is using it right now. This applies to AI
  coding agents the same way every other rule in this document does — it is not a suggestion to
  skip because a task looks small.
- **`release/x.y`** — one long-lived branch per *minor* version line, cut from `dev` the first
  time that line is frozen for a release, then **reused for every subsequent patch release on
  that same line** (`x.y.0`, `x.y.1`, `x.y.2`, ...) — not re-cut each time. Only stabilization
  fixes land here (small, reviewed PRs); `dev` stays open for everyone else's next-cycle work.
  Each time the branch is clean, it is promoted into `main` and tagged `vX.Y.Z`, then merged back
  into `dev` so the stabilization fixes aren't lost on the next cycle. A *new* `release/x.y`
  branch is cut only when the project actually decides to move to a new minor version — not on
  every release. (Corrected 2026-12-17: `release/0.1`, `0.2`, and `0.3` had each been cut fresh
  per release while the project stayed on the `v0.1.x` line throughout — a naming slip, not an
  intentional minor bump each time. `release/0.1` has been fast-forwarded to catch up with
  `main`/the now-defunct `release/0.2`/`0.3`, and is the one ongoing branch for `v0.1.x` from here
  on; the old `release/0.2`/`0.3` branches are left as historical artifacts, already merged into
  `main`, not deleted.)
- **`hotfix/x.y.z`** — cut directly from `main` for an urgent production fix that can't wait for
  the next release. Merged into `main` (tag the patch release) and immediately back-merged into
  `dev`.

## Who merges what

- Nobody pushes directly to `dev` or `main` — both are protected. Every change lands via pull
  request, author included.
- Only the **administrator** (currently: Fouchger) merges into `dev` and `main`. Anyone else
  (human or AI agent) opens the PR and stops there — they do not click merge themselves, and they
  do not ask to be trusted to merge "just this once."
- This is enforced by a GitHub ruleset on `main` and `dev` (require pull request, block force-push,
  block deletion, no bypass actors — see "Enforcement" below), not just by convention.

## Flow

```
feature/x --PR--> dev --freeze: cut release/1.2--> release/1.2 --promote--> main (tag v1.2.0)
                    ^                                    |
                    +--------------- merge back ---------+

main --cut hotfix--> hotfix/1.2.1 --PR--> main (tag v1.2.1)
                                      \--> PR into dev too
```

## Freeze / release process

1. When `dev` is ready to stabilize for a release, freeze on `release/x.y` — the existing branch
   for that minor line if one already exists (the normal case: another patch on the current
   line), or a freshly cut one only if this is genuinely the first release of a new minor version.
2. Only bugfixes targeting that release land on `release/x.y` (small PRs, reviewed and merged by
   the administrator same as any other branch). `dev` keeps accepting unrelated feature work for
   the next cycle — freezing a release never blocks work that isn't part of it.
3. Once `release/x.y` is stable, the administrator promotes it: merge/fast-forward into `main`,
   tag `vX.Y.Z`, and merge `release/x.y` back into `dev` to carry forward any stabilization fixes.
   The branch itself isn't deleted or re-cut afterward — it sits ready for the *next* patch on the
   same line.
4. `main` now reflects exactly what's in production. See `AGENTS.md`'s distribution-obligations
   section (GPL-3.0 conveying requirements) before publishing a binary/image built from this tag.

## Hotfixes

1. Cut `hotfix/x.y.z` from `main`.
2. Fix, open a PR, administrator merges into `main`, tag the patch release.
3. Immediately open a second PR merging the same fix into `dev`, so the next promotion doesn't
   reintroduce the bug. Don't skip this step even under time pressure — it's exactly how a fixed
   bug comes back.

## Naming

| Prefix | For |
|---|---|
| `feature/<issue#>-<slug>` | new functionality |
| `fix/<issue#>-<slug>` | non-urgent bug fix |
| `chore/<issue#>-<slug>` | tooling, docs, dependency bumps, governance |
| `release/<x.y>` | stabilization branch for a release |
| `hotfix/<x.y.z>` | urgent production fix |

## Enforcement (GitHub)

- `main` and `dev` require a pull request before any change lands — direct pushes are blocked for
  everyone, administrator included, so even the administrator's own change goes through a PR with
  a reviewable diff (and, once CI exists, a CI run).
- Force-pushes and branch deletion are blocked on both.
- Today there is exactly one collaborator with write access to this repository (the
  administrator), so in practice only they can merge regardless of review count. If/when
  additional collaborators or automated tokens get write access, revisit this file and tighten
  the ruleset (e.g. required approving reviewers, a `CODEOWNERS` entry, or restricting which
  actors may bypass the rules) rather than relying on "there's only one of us."
- Required status checks: the CI workflow (`.github/workflows/ci.yml`, added with #41) runs on
  every pull request into `dev`, and is wired as a required check via branch protection.

## Versioning and image tagging (#41)

Castrarium follows [Semantic Versioning](https://semver.org/) (`MAJOR.MINOR.PATCH`), decided
once a `release/x.y` branch is cut (see "Branch model" above) — `dev` itself is never tagged or
versioned.

- Cutting `release/x.y` is the commitment to a specific `x.y` line; it does not yet produce a
  tag or an image on its own.
- Merging `release/x.y` into `main` and tagging that merge commit `vx.y.0` is what actually cuts
  the release. CI builds and publishes `ghcr.io/fouchger/castrarium:x.y.0` (immutable, never
  overwritten) from that tag, and moves the floating `ghcr.io/fouchger/castrarium:latest` tag to
  point at it.
- A `hotfix/x.y.z` merged into `main` gets tagged `vx.y.z` the same way — a new immutable image
  tag, `latest` moved to it too (assuming `x.y.z` is still the newest released line; an older
  line's hotfix does not move `latest`).
- Every merge into `dev` also publishes `ghcr.io/fouchger/castrarium:dev` (floating, overwritten
  on every merge) — useful for testing the next release's state ahead of a `release/x.y` cut, not
  meant for production use (no stability guarantee, unlike a numbered tag).
- A built image's `THIRD_PARTY_LICENSES/` and `NOTICE.md` (baked in per `AGENTS.md` §7) always
  reflect exactly what's in the source tree at the tag/commit the image was built from — there is
  no separate versioning for those beyond the image's own tag.
- **Every `vX.Y.Z` tag is also a real GitHub Release, automatically (#215)** — not a separate
  manual step. The same CI run that publishes the image (`.github/workflows/ci.yml`'s `image`
  job) creates the Release: title `vX.Y.Z`, notes extracted verbatim from that version's own
  `CHANGELOG.md` section (the existing source of truth for what a release contains, not GitHub's
  auto-generated commit/PR list), with a `Full Changelog: vPREV...vX.Y.Z` comparison link and the
  build's SBOM attached as a downloadable asset. A pushed tag with no corresponding Release is a
  bug in this pipeline, not an acceptable gap — if you ever see one, check the `image` job's run
  for that tag rather than creating the Release by hand.

This scheme, the CI workflow that implements the actual build/publish steps, and the SBOM/
license-review tooling that should run alongside it are all tracked as this repository matures;
see #41 and its follow-up issues for what's actually wired up versus still planned.
