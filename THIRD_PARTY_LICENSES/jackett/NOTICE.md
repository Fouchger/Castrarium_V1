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
| Batch 1 (#239) | `internal/indexers/definitions/jackett/*.yaml` (28 files: 0magnet, acgrip, bigfangroup, blueroms, btetree, crackingpatching, damagnet, ehentai, eztv, filemood, freejavtorrent, kickasstorrents-ws, limetorrents, linuxtracker, mactorrentsdownload, magnetcat, nipponsei, onejav, plugintorrent, shanaproject, sukebeinyaasi, tokyotosho, torrentdownload, torrentdownloads, torrentkitty, uindex, vstorrent, vsttorrents) | `Jackett/Jackett` @ `326c35bd6aa3ed216e7f676069e88fb2dc083205`, each file's own `src/Jackett.Common/Definitions/<id>.yml` | Row/field selectors, filter chains, category mappings, and search-request shape translated 1:1 in meaning into Castrarium's own YAML schema (`internal/indexers/definition`) -- not an algorithmic rewrite of the scraping logic, a format/engine translation | Settings-driven config values (no config system yet) baked to their published defaults; `.Today.Year` -> `currentYear` template func; grab-time-only download-resolution blocks (`download:`, `infohash:`) dropped as out of scope; per-file header in each `.yaml` documents its own specific deviations | Castrarium session, 2026-12-18; manually verified live against each site's real search response (see individual file headers for sites confirmed blocked on FlareSolverr/ByParr, #238, pending separately) |

Originally selected from the 48 indexers configured on the reference Prowlarr instance (#239's
own batch-1 scope); 20 are not in this batch. 18 for reasons unrelated to translation quality,
each disclosed in the issue/PR: 3 are native Prowlarr C# code, not Jackett YAML at all (Knaben,
SubsPlease, TorrentsCSV); 2 were deliberately removed by Jackett's own maintainers (btstate,
torrentcore); 9 return JSON rather than HTML (including TorrentLeech, the one login-gated site in
the original 48 -- JSON-response support is tracked as a future engine extension); 1 needs regex
lookahead/lookbehind, which Go's RE2 engine cannot support at all (nyaasi); 1 needs a JS-based
redirect-chain a plain HTTP client can't follow (btdirectory); 2 have sites that are themselves
currently unreachable (mixtapetorrent: TLS/connection failure; torrentproject2: expired domain).
The remaining 2 (1337x, 52bt) were read and scoped but not translated in this batch purely for
session time -- both are genuinely translatable with the engine as it stands, left for a follow-up
batch rather than rushed.
