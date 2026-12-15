# Overseerr / Jellyseerr / Seerr

- **Upstream:**
  - https://github.com/sct/overseerr (original project; the upstream README now states it is
    archived/superseded by Seerr — kept here as the historical origin of the ported logic)
  - https://github.com/Fallenbagel/jellyseerr (Jellyfin-focused fork of Overseerr)
  - https://github.com/seerr-team/seerr (the current, unified successor merging Overseerr and
    Jellyseerr)
- **License:** MIT License — full text at [`../MIT.txt`](../MIT.txt)
- **Copyright:** Overseerr/Jellyseerr/Seerr contributors (see each upstream repository's own
  `LICENSE` file for the authoritative copyright holders — originally attributed to the Overseerr
  author "sct")

## How Castrarium uses this project

Castrarium's media-request domain (`internal/requests/`) reimplements Overseerr/Jellyseerr/Seerr's
functionality (a user-facing request portal for movies/series/music that queues approved requests
into the movies/series/music domains) in Go. Where specific request-workflow logic, approval
rules, or notification flows are translated or adapted from this TypeScript codebase rather than
designed independently, the Go file carries a header identifying the exact upstream project, file,
and commit it was ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

MIT is a permissive, GPL-3.0-compatible license: Castrarium may combine ported MIT-licensed logic
into its overall GPL-3.0-licensed codebase, provided the original MIT copyright notice and
permission notice are preserved. This NOTICE file, together with the required header on each
ported file, satisfies that requirement.

## Files containing ported/adapted Overseerr/Jellyseerr/Seerr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no Overseerr/Jellyseerr/Seerr code ported yet — this is a planning-stage scaffold.
