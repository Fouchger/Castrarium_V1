# Radarr

- **Upstream:** https://github.com/Radarr/Radarr
- **License:** GNU General Public License v3.0 (GPL-3.0) — full text at [`../GPL-3.0.txt`](../GPL-3.0.txt)
- **Copyright:** Radarr contributors (Radarr is a fork of Sonarr/NzbDrone; see the upstream
  repository's own `LICENSE.md` for the authoritative copyright years and holders)

## How Castrarium uses this project

Castrarium's movie-acquisition domain (`internal/movies/`) reimplements Radarr's functionality
(movie library management, quality profiles, release searching/grabbing/renaming) in Go. Where
specific algorithms, data models, or parsing logic are translated or adapted from Radarr's C#
source rather than designed independently, the Go file carries a header identifying the exact
upstream file/commit it was ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

Because this is a derivative work under GPL-3.0, every Castrarium source file containing ported
Radarr logic is itself licensed under GPL-3.0 (consistent with Castrarium's overall license, see
[`/LICENSE`](../../LICENSE)), and this NOTICE file documents the relationship as required by
GPL-3.0 §5.

## Files containing ported/adapted Radarr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no Radarr code ported yet — this is a planning-stage scaffold.
