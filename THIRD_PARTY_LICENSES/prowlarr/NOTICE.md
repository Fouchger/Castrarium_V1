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

## The indexer definitions catalog (#184, revised by ADR 0003)

Prowlarr's Add Indexer flow lists hundreds of known sites — a bundled "definitions catalog" in the
sense `/AGENTS.md`'s attribution rules call out. **This catalog is not part of Prowlarr/Prowlarr's
own GPL-3.0 codebase at all** — tracing it (via `Prowlarr/Indexers`, which has no `LICENSE` file of
its own) leads to `Jackett/Jackett`, so provenance and attribution for anything ported from this
catalog is tracked against **Jackett**, not Prowlarr — see
[`../jackett/NOTICE.md`](../jackett/NOTICE.md) and
[ADR 0003](../../docs/adr/0003-jackett-definitions-ported-under-gpl2-section9.md) for the full
basis (an initial, more conservative review,
[ADR 0002](../../docs/adr/0002-indexer-definitions-catalog-not-ported.md), had concluded the
opposite; ADR 0003 explains why that was revisited).

The 56 hardcoded `.cs` indexer implementations under Prowlarr/Prowlarr's own
`src/NzbDrone.Core/Indexers/Definitions/` are unaffected by this section — those genuinely are part
of Prowlarr's own GPL-3.0 source and remain governed by the table above if/when any of them is
ever ported.
