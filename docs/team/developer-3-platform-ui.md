# Developer 3: platform, security and frontend

You keep the others safe to work (CI, backups), make the product secure and installable, and give it its look. Read
the [team rules](README.md), then the [target architecture](../design/target-architecture.md).

**Yours:** compose files, Dockerfiles, `.github/`, `install.sh`, `internal/{auth,db}` infrastructure,
`internal/dockerctl`, Seerr features (users, requests, media servers, notifications), the `web/` shell, theme and
shared components.
**Not yours:** grab, track, import (Developer 1); parsing, matching, indexers (Developer 2).

## Work, in order

| # | Task | Issues | Done when |
|---|---|---|---|
| 1 | **CI gates and database tests.** Start now | #560, #561 | No image is published unless tests, including database tests, pass |
| 2 | **Backup, restore, migration protection.** Developer 1 is waiting | #718, #724, #717 | A backup restores; a bad migration is refused |
| 3 | Security findings | #576 and its sub-issues | Sub-issues closed |
| 4 | Platform findings and supported base images | #556 and its sub-issues, #670 | Sub-issues closed |
| 5 | `castrarium-worker` in the compose files (process code is Developer 1's) | open an issue | Worker starts healthy; only the app reaches Docker |
| 6 | Purple theme and Sonarr 5 shell, using [theme-purple.css](../design/theme-purple.css) | open issues | Shell matches the design; every existing URL still works; logo shown |
| 7 | Seerr features and URL redirects | #687, #688, #689, #690, #703, #704 | Acceptance criteria in each issue |

Restyle a feature page only when its owner has no open pull request on it. For request status and availability,
Developer 1 owns the calculation; you own the screens.
Also yours: the other findings under #682, #702 and #714, except those the other briefs name.
Later: subtitles (Bazarr).

## Start your session with

> I am Developer 3. Read docs/team/README.md, docs/team/developer-3-platform-ui.md and
> docs/design/target-architecture.md. Then take my next unblocked task: assign the issue to me, work in a new
> worktree and branch, and open a pull request into dev.
