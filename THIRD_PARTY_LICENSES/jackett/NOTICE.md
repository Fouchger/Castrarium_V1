# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **License:** GNU General Public License v2.0 (GPL-2.0) — the plain version-2 text, as published
  in upstream's own `LICENSE` file. No "or (at your option) any later version" grant is stated in
  any per-file header in that repository (checked a sampled source file,
  `src/Jackett.Common/IndexerException.cs` — no header at all) or in the README.
- **Copyright:** The Jackett project contributors.

## How Castrarium uses this project

Castrarium ports Jackett's per-site indexer definitions (login flow, search parameters, category
mappings, response-parsing rules) into its own originally-structured Go-based indexer definition
format, under Castrarium's own GPL-3.0 license.

**Basis for doing so under GPL-3.0:** GPL-2.0 §9 provides that "if the Program does not specify a
version number of this License, you may choose any version ever published by the Free Software
Foundation." Jackett's own files carry no per-file version notice, so Castrarium relies on that
fallback to treat Jackett's code as available under any GPL version, including GPL-3.0. This is a
disclosed interpretation Castrarium's administrator chose to rely on after reviewing the
ambiguity — not an uncontested reading, and not one Jackett's own maintainers have confirmed (a
community member asked them to state the license explicitly in
[`Prowlarr/Indexers#1087`](https://github.com/Prowlarr/Indexers/issues/1087) and never received an
answer). Full reasoning:
[`/docs/adr/0003-jackett-definitions-ported-under-gpl2-section9.md`](../../docs/adr/0003-jackett-definitions-ported-under-gpl2-section9.md)
(supersedes [ADR 0002](../../docs/adr/0002-indexer-definitions-catalog-not-ported.md), which
originally declined to port this catalog on the more conservative reading).

## Files containing ported/adapted Jackett definitions

Given the scale (~589 upstream files), provenance is tracked **per translation batch** rather than
per individual site, per #184's own acceptance criteria allowing this grouping when per-file
entries would be impractical. Each batch's entry below must record: the Castrarium files it
produced, the exact Jackett commit(s) each definition in the batch was read from, the nature of
the translation (format/engine change, not an algorithmic rewrite of the scraping logic itself),
and who reviewed it.

| Batch | Castrarium files | Jackett source @ revision | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no definitions ported yet — the engine this format needs is built first, then batches
land behind it.
