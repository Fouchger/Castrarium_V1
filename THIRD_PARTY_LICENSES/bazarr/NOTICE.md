# Bazarr

- **Upstream:** https://github.com/morpheus65535/bazarr
- **License:** GNU General Public License v3.0 (GPL-3.0) — full text at [`../GPL-3.0.txt`](../GPL-3.0.txt)
- **Copyright:** Bazarr contributors (see the upstream repository's own license file for the
  authoritative copyright years and holders)

## How Castrarium uses this project

Castrarium's subtitle domain (`internal/subtitles/`) reimplements Bazarr's functionality
(subtitle provider search, scoring, download, and syncing against movie/series files) in Go.
Bazarr is a Python project; where specific provider-scraping logic, scoring heuristics, or sync
algorithms are translated or adapted from Bazarr's Python source rather than designed
independently, the Go file carries a header identifying the exact upstream file/commit it was
ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

Because this is a derivative work under GPL-3.0, every Castrarium source file containing ported
Bazarr logic is itself licensed under GPL-3.0 (consistent with Castrarium's overall license, see
[`/LICENSE`](../../LICENSE)), and this NOTICE file documents the relationship as required by
GPL-3.0 §5.

## Files containing ported/adapted Bazarr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no Bazarr code ported yet — this is a planning-stage scaffold.
