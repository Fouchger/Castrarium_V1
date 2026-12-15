# Prowlarr

- **Upstream:** https://github.com/Prowlarr/Prowlarr
- **License:** GNU General Public License v3.0 (GPL-3.0) — full text at [`../GPL-3.0.txt`](../GPL-3.0.txt)
- **Copyright:** Prowlarr contributors (built on the Sonarr/NzbDrone codebase; see the upstream
  repository's own `LICENSE.md` for the authoritative copyright years and holders)

## How Castrarium uses this project

Castrarium's indexer-management domain (`internal/indexers/`) reimplements Prowlarr's
functionality (indexer configuration, Torznab/Newznab protocol clients, search aggregation across
indexers, and feeding results to the movies/series/music domains) in Go. Where specific indexer
protocol handling, capability parsing, or search-aggregation logic is translated or adapted from
Prowlarr's C# source rather than designed independently, the Go file carries a header identifying
the exact upstream file/commit it was ported from, per the convention in
[`/AGENTS.md`](../../AGENTS.md).

Because this is a derivative work under GPL-3.0, every Castrarium source file containing ported
Prowlarr logic is itself licensed under GPL-3.0 (consistent with Castrarium's overall license, see
[`/LICENSE`](../../LICENSE)), and this NOTICE file documents the relationship as required by
GPL-3.0 §5.

## Files containing ported/adapted Prowlarr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no Prowlarr code ported yet — this is a planning-stage scaffold.
