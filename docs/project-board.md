# Project board

Project: [github.com/users/Fouchger/projects/8](https://github.com/users/Fouchger/projects/8)
("Castrarium"). This is the single source of truth for what's being worked on, by whom, and in
what state. If it isn't tracked here, it isn't approved work — see "The rule" below.

## The rule

**Every piece of development work is an issue, and that issue exists on this board before work
starts.** No branch, no PR, no "quick fix" without a tracked issue behind it. If work is needed
that doesn't have an issue yet, the first step is creating the issue (with Phase, Priority, and
Castrarium ID set — see "Fields" below), not writing code.

**Assign yourself before you start.** Set yourself as the issue's Assignee before you move Status
to "In Progress" or open a branch for it. The **Unassigned Tasks** view exists specifically to
surface anything nobody has claimed yet — if you're picking up new work, start there.

## Fields, and who updates them

| Field | Who sets it | When |
|---|---|---|
| **Title / body** | whoever files the issue | at creation |
| **Castrarium ID** | whoever files the issue | at creation — see "Castrarium ID format" below |
| **Phase** | whoever files the issue (administrator adjusts if it changes) | at creation |
| **Priority** (P0–P3) | whoever files the issue | at creation |
| **Milestone** | administrator | at creation or triage |
| **Assignees** | the developer picking it up | before starting work |
| **Status** | mostly automatic — see "Automation" below; developer sets **Blocked** manually | continuously |
| **Linked pull requests** | automatic, once your PR references the issue | when you open the PR |
| **Reviewers** | administrator | when reviewing |
| **Sub-issues progress** | automatic | continuously |
| **Compliance-sensitive** | whoever files the issue | at creation — set **Yes** if the work involves porting/adapting code from one of the projects in [`NOTICE.md`](../NOTICE.md) (Radarr, Sonarr, Lidarr, Prowlarr, Bazarr, Overseerr/Jellyseerr/Seerr), so it's easy to find everything `AGENTS.md`'s attribution rules apply to |

### Castrarium ID format

`P<phase-number>.<sequence>`, e.g. `P0.1`, `P0.2`, `P1.1`. Matches the `Phase` field (`Phase 0`,
`Phase 1`, …) so an ID alone tells you which phase it belongs to. This is a stable reference you
can use in design docs and commit messages even before you know the GitHub issue number, or after
it's renumbered/moved. It is not a replacement for the issue number — use the issue number
(`#123`) for branch names and "Closes #123" in PRs (see below); use the Castrarium ID in
documents and discussion where a GitHub-specific number would be meaningless out of context.

## Milestones

Milestones group issues by functional domain — a different axis from `Phase` (which tracks
delivery sequencing). Set an issue's Milestone to whichever of these it belongs to:

| Milestone | Covers | Castrarium package | Modeled on | License / attribution |
|---|---|---|---|---|
| **Admin** | Accounts, roles and permissions, first-run setup, application-wide settings | `internal/auth/`, `internal/config/` | Original Castrarium scope — no single upstream equivalent | — |
| **Login & Search** | Signing in and finding what you want: the discovery/request-portal experience | `internal/requests/`, `internal/auth/` | Overseerr/Jellyseerr/Seerr-equivalent domain | [`THIRD_PARTY_LICENSES/seerr`](../THIRD_PARTY_LICENSES/seerr/NOTICE.md) — MIT |
| **Indexers** | Indexer configuration, Torznab/Newznab clients, cross-indexer search aggregation | `internal/indexers/` | Prowlarr-equivalent domain | [`THIRD_PARTY_LICENSES/prowlarr`](../THIRD_PARTY_LICENSES/prowlarr/NOTICE.md) — GPL-3.0 |
| **Movies** | Movie library management, quality profiles, release grabbing/renaming | `internal/movies/` | Radarr-equivalent domain | [`THIRD_PARTY_LICENSES/radarr`](../THIRD_PARTY_LICENSES/radarr/NOTICE.md) — GPL-3.0 |
| **TV Series** | Series/season/episode tracking, release grabbing/renaming | `internal/series/` | Sonarr-equivalent domain | [`THIRD_PARTY_LICENSES/sonarr`](../THIRD_PARTY_LICENSES/sonarr/NOTICE.md) — GPL-3.0 |
| **Music** | Artist/album tracking, release grabbing/renaming | `internal/music/` | Lidarr-equivalent domain | [`THIRD_PARTY_LICENSES/lidarr`](../THIRD_PARTY_LICENSES/lidarr/NOTICE.md) — GPL-3.0 |
| **Subtitles** | Subtitle provider search, scoring, download, syncing | `internal/subtitles/` | Bazarr-equivalent domain | [`THIRD_PARTY_LICENSES/bazarr`](../THIRD_PARTY_LICENSES/bazarr/NOTICE.md) — GPL-3.0 |
| **Downloaders** | Talking to externally-run, unmodified qBittorrent and Gluetun containers through their own APIs | `internal/downloadclients/qbittorrent/`, `internal/vpn/gluetun/` | Integrates with, does not fork or modify | [`THIRD_PARTY_LICENSES/qbittorrent`](../THIRD_PARTY_LICENSES/qbittorrent/NOTICE.md) and [`THIRD_PARTY_LICENSES/gluetun`](../THIRD_PARTY_LICENSES/gluetun/NOTICE.md) |
| **Release & Deployment** | Cross-cutting: Dockerfile/compose hardening, CI, SBOM/license review, versioning, the production image itself | none specific — spans `deploy/`, CI config, and whatever the build needs | Original Castrarium scope — no upstream equivalent | — |

A milestone description naming an upstream project is identifying what Castrarium's own domain is
*modeled on* or *talks to* — never a claim of being that project, a fork of it, or officially
affiliated with it. Keep that framing when writing or editing a milestone description; see
`AGENTS.md`'s "Trademarks and branding" rule.

## V1 scope: completing the Seerr rewrite (decided 2026-12-15)

The first production-deployable image is scoped as a genuine Seerr-equivalent: a request portal
that talks to the user's **own, separately-run Radarr and Sonarr instances** over their APIs —
exactly what real Seerr does. It does not reimplement Radarr or Sonarr itself.

This matters because it's easy to conflate two different things that sound similar:

- **"External media server integration"** (#43) — a thin HTTP *client* to someone else's
  already-running Radarr/Sonarr, used to send an approved request somewhere. In scope for v1.
  Lives under `internal/requests/` (or a new `internal/mediaservers/`), **not**
  `internal/movies/`/`internal/series/`.
- **The Movies (#8) and TV Series (#9) milestones** — Castrarium *becoming* a Radarr/Sonarr
  replacement itself (library management, quality profiles, grabbing/renaming on disk). This is
  a separate, later effort. Both stay empty placeholders for v1 — see the deferral comment on
  each issue.

Also deferred past v1, for the same reason (not part of what real Seerr does at all): **Indexers**
(#7, Prowlarr-equivalent) and **Downloaders** (#12, qBittorrent/Gluetun orchestration) — v1 never
talks to an indexer or a download client directly; that's the external Radarr/Sonarr's job.
**Music** (#10) and **Subtitles** (#11) are deferred further still — real Seerr has neither
feature at all, so these are pure Castrarium extensions beyond what "completing the Seerr
rewrite" means.

What **is** in v1 scope, newly tracked as of this decision (all under Login & Search or Admin,
Phase 1): #40 (the frontend — `web/` is currently an empty placeholder), #41 (the production
Docker image itself), #42 (Media/MediaRequest data model), #43 (external Radarr/Sonarr clients),
#44 (request workflow), #45 (discover/browse), #46 (media detail pages), #47 (issue/problem
reporting), #48 (watchlist sync), #49 (a real settings subsystem, replacing env-var-only config),
#50 (outbound notifications), #51 (blocklist).

### `Status` vs `Roadmap Status` — these are two different fields, don't confuse them

- **`Status`** (`Todo` / `In Progress` / `Blocked` / `Done`) is the field you, the developer,
  actually touch. It drives the **Active Work**, **Blocked Tasks**, and **Completed Tasks**
  views, and it's mostly automated — see below.
- **`Roadmap Status`** (`Proposed` / `Planned` / `Ready` / `Needs Owner` / `In Progress` /
  `Blocked` / `In Review` / `Done`) is a separate, more granular field for phase/roadmap
  *planning* maturity, maintained by the administrator for the **Roadmap by Phase** view. You
  don't need to touch it day-to-day; if you're not sure whether something you're doing is
  "planning" or "execution," you're asking about `Status`.

## Automation (already configured — don't duplicate it by hand)

The project's built-in workflows handle most `Status` transitions automatically:

- **Auto-add to project** — adds the item to the board when it's created in the repo. **Confirmed
  unreliable in practice** (#179 — 37 issues filed via the API in one session never got picked up,
  had to be added by hand with `gh project item-add`): check Project 8 → Settings → Workflows →
  "Auto-add to project" is actually turned on if you notice a new issue missing from the board.
  As a backstop that doesn't depend on that setting,
  [`.github/workflows/add-to-project.yml`](../.github/workflows/add-to-project.yml) runs on every
  `issues: opened` event and adds it directly — needs a classic PAT with `repo`+`project` scopes
  in the `ADD_TO_PROJECT_PAT` repo secret (the administrator's to create; `GITHUB_TOKEN` can't
  manage a user-owned Projects v2 board). If a new issue still isn't appearing on the board, check
  this workflow's run in the Actions tab before assuming the native setting is the problem.
- **Item added to project** → sets `Status: Todo`.
- **Pull request linked to issue** → sets `Status: In Progress` the moment a PR references the
  issue (see "Linking your PR" below).
- **Pull request merged** → sets `Status: Done`.
- **Item closed** → sets `Status: Done` (covers an issue closed without a PR, e.g. "not planned").
- **Auto-close issue** → closes the issue once `Status` becomes `Done`.
- **Auto-add sub-issues to project** → child issues created under a tracked parent are added
  automatically.

What this means in practice: you usually don't set `Status` to `In Progress` or `Done` by hand —
opening your PR and merging it does that for you. The one transition that **is** manual:

- **Setting `Status: Blocked`.** Do this the moment you're actually stuck — don't leave an issue
  silently sitting at `In Progress` while nothing is happening. Leave a comment on the issue
  explaining what it's blocked on (a decision, a dependency, another issue number) so anyone
  looking at **Blocked Tasks** knows what to chase. Move it back to `In Progress` yourself once
  you're unblocked.

## Linking your PR to its issue

Reference the issue in the PR description so the automation above actually fires — e.g. `Closes
#123` for work that finishes the issue, or `Part of #123` for a partial step (this still links
the PR for visibility, but won't auto-close the issue on merge; move a multi-PR issue's own
`Status` by hand if the automation doesn't cover it). This also satisfies `AGENTS.md`'s git/review
rule to link the issue in every PR.

## Branch naming, tying back to `docs/release-and-branch-strategy.md`

Every `feature/`, `fix/`, or `chore/` branch should reference the issue it implements:

```
feature/123-short-slug
fix/124-short-slug
chore/125-short-slug
```

This makes the connection between branch, issue, and board obvious without having to open GitHub
to check. See [`release-and-branch-strategy.md`](release-and-branch-strategy.md) for the rest of
the branching policy (feature → `dev`, release/hotfix flow, administrator-only merges).
