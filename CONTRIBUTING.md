# Contributing

## Before you start

Read [`AGENTS.md`](AGENTS.md) for the repository layout, Go conventions, and — most importantly —
the license/attribution rules that apply whenever you port or adapt logic from one of the upstream
projects listed in [`NOTICE.md`](NOTICE.md) (Radarr, Sonarr, Lidarr, Prowlarr, Bazarr,
Overseerr/Jellyseerr/Seerr). Those rules are not optional style guidance; they are how this project
stays license-compliant while reusing ideas and logic from GPL-3.0 and MIT projects.

## Find or file the issue first

Full policy: [`docs/project-board.md`](docs/project-board.md). Every piece of work starts as an
issue tracked on the [Castrarium project board](https://github.com/users/Fouchger/projects/8) —
check **Unassigned Tasks** for something to pick up, or file a new issue (with Phase, Priority,
and a Castrarium ID) if the work isn't tracked yet. **Assign yourself to the issue before you
branch.**

## Branching

Full policy: [`docs/release-and-branch-strategy.md`](docs/release-and-branch-strategy.md).

1. Branch from `dev`, naming it after the issue you're working:
   `git checkout dev && git pull && git checkout -b feature/123-your-slug`
   (or `fix/123-your-slug`, `chore/123-your-slug`).
2. Do your work on that branch, keeping it reasonably in sync with `dev` as it moves. If you get
   stuck, set the issue's `Status` to `Blocked` and comment why.
3. Open a pull request **into `dev`**, referencing the issue (`Closes #123` or `Part of #123`).
   `main` and `dev` are both protected — you cannot push to them directly, and the PR will not
   merge itself.
4. Wait for the administrator to merge it. Do not ask for merge access, and do not merge it
   yourself even if you technically could.

## Porting code from an upstream project

1. Confirm the project is one of the ones listed in [`NOTICE.md`](NOTICE.md) with a compatible
   license (GPL-3.0 or MIT). If it isn't, ask before porting anything from it.
2. Add the required attribution header to the top of the Go file (format in
   [`AGENTS.md`](AGENTS.md)).
3. Update the matching `THIRD_PARTY_LICENSES/<project>/NOTICE.md` "Files containing ported/adapted
   code" list in the **same commit/PR**.
4. Write tests that pin down the behavior you're preserving from the original.

## Pull requests

- Keep PRs scoped to one domain or concern.
- If a PR ports code, that's worth its own commit, separate from the commit that wires the ported
  code into a handler, job, or API route.
- Run `go build ./...`, `go vet ./...`, and the test suite before opening a PR.

## Reporting issues

Use GitHub Issues on this repository. Include what you expected, what happened, and — for
anything touching the qBittorrent or Gluetun integration — the versions of those containers you're
running, since Castrarium only talks to their published APIs and never modifies them.
