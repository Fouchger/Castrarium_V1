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
- **`release/x.y`** — cut from `dev` when freezing for a release. Only stabilization fixes land
  here (small, reviewed PRs); `dev` stays open for everyone else's next-cycle work. Once the
  release branch is clean, it is promoted into `main` and tagged `vX.Y.Z`, then merged back into
  `dev` so the stabilization fixes aren't lost on the next cycle.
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

1. When `dev` is ready to stabilize for a release, cut `release/x.y` from `dev`.
2. Only bugfixes targeting that release land on `release/x.y` (small PRs, reviewed and merged by
   the administrator same as any other branch). `dev` keeps accepting unrelated feature work for
   the next cycle — freezing a release never blocks work that isn't part of it.
3. Once `release/x.y` is stable, the administrator promotes it: merge/fast-forward into `main`,
   tag `vX.Y.Z`, and merge `release/x.y` back into `dev` to carry forward any stabilization fixes.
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
- Required status checks will be added once CI exists — there is none yet. See `AGENTS.md`'s
  "do not invent commands" rule; don't claim a check is required/passing before it's real.
