# Lidarr

- **Upstream:** https://github.com/Lidarr/Lidarr
- **License:** GNU General Public License v3.0 (GPL-3.0) — full text at [`../GPL-3.0.txt`](../GPL-3.0.txt)
- **Copyright:** Lidarr contributors (Lidarr is a fork of the Sonarr/NzbDrone codebase adapted
  for music; see the upstream repository's own `LICENSE.md` for the authoritative copyright years
  and holders)

## How Castrarium uses this project

Castrarium's music domain (`internal/music/`) reimplements Lidarr's functionality (artist/album
library management, quality profiles, release searching/grabbing/renaming for music) in Go.
Where specific algorithms, data models, or parsing logic are translated or adapted from Lidarr's
C# source rather than designed independently, the Go file carries a header identifying the exact
upstream file/commit it was ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

Because this is a derivative work under GPL-3.0, every Castrarium source file containing ported
Lidarr logic is itself licensed under GPL-3.0 (consistent with Castrarium's overall license, see
[`/LICENSE`](../../LICENSE)), and this NOTICE file documents the relationship as required by
GPL-3.0 §5.

## Files containing ported/adapted Lidarr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no Lidarr code ported yet — this is a planning-stage scaffold.
