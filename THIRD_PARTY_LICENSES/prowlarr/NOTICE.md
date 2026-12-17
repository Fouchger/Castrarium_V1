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

## Reviewed and declined: the indexer definitions catalog (#184)

Prowlarr's Add Indexer flow lists hundreds of known sites — a bundled "definitions catalog" in the
sense `/AGENTS.md`'s attribution rules call out. **This catalog is not part of Prowlarr/Prowlarr's
own GPL-3.0 codebase at all**, so it is not covered by this NOTICE and was never eligible for the
straightforward port the rest of this file describes. Full review, evidence, and reasoning:
[`/docs/adr/0002-indexer-definitions-catalog-not-ported.md`](../../docs/adr/0002-indexer-definitions-catalog-not-ported.md).

Summary for this ledger: the catalog is fetched at runtime from `https://indexers.prowlarr.com/`,
backed by the separate `Prowlarr/Indexers` repository (no `LICENSE` file of its own), which syncs
its definitions from `Jackett/Jackett` — licensed **GPL-2.0 only** (no "or later" grant found
anywhere in that repo). GPL-2.0-only code cannot be incorporated into Castrarium's GPL-3.0 codebase
as a combined work under the FSF's own GPL compatibility rules. **Decision: Castrarium does not
port, bundle, or otherwise include this catalog, in any form.** Castrarium supports any
Torznab/Newznab-compatible indexer via its own originally-authored protocol clients
(`internal/indexers/torznab`, `internal/indexers/newznab`) and manual add-by-URL, the same way
Radarr/Sonarr/Prowlarr already support a "Generic Torznab/Newznab" indexer today — this was never a
porting question, since Torznab/Newznab are open protocol specs, not copyrightable scraping logic.

The 56 hardcoded `.cs` indexer implementations under Prowlarr/Prowlarr's own
`src/NzbDrone.Core/Indexers/Definitions/` are unaffected by this section — those genuinely are part
of Prowlarr's own GPL-3.0 source and remain governed by the table above if/when any of them is
ever ported.
