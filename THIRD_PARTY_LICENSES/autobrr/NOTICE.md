# autobrr

- **Upstream:** https://github.com/autobrr/autobrr
- **License:** GNU General Public License v2.0-or-later (GPL-2.0-or-later) — confirmed via its own
  per-file SPDX headers (e.g. `internal/announce/announce.go`:
  `// SPDX-License-Identifier: GPL-2.0-or-later`), not inferred from the repository's top-level
  `LICENSE` file alone. Unlike Jackett (see [`../jackett/NOTICE.md`](../jackett/NOTICE.md)),
  autobrr states the "or later" grant explicitly, so there is no interpretation question here:
  GPL-2.0-or-later is exactly the case GPL-3.0 is designed to absorb.
- **Copyright:** Ludvig Lundgren and the autobrr contributors (per its own file headers' copyright
  line).

## How Castrarium uses this project

Castrarium's real-time announce-automation domain (`internal/autobrr/`, scope reserved by #240)
reimplements autobrr's functionality — IRC/RSS announce monitoring, filter matching, and
real-time push to a download client or another Castrarium domain — in Go. Where specific parsing,
filter-matching, or announce-protocol logic is translated or adapted from autobrr's Go source
rather than designed independently, the Castrarium file carries a header identifying the exact
upstream file/commit it was ported from, per the convention in [`/AGENTS.md`](../../AGENTS.md).

Because this is a derivative work under GPL-3.0 (autobrr's own GPL-2.0-or-later license permits
this), every Castrarium source file containing ported autobrr logic is itself licensed under
GPL-3.0 (consistent with Castrarium's overall license, see [`/LICENSE`](../../LICENSE)), and this
NOTICE file documents the relationship as required by GPL-3.0 §5.

## Files containing ported/adapted autobrr code

Updated as ported code lands, with a full provenance record per file (format required by
[`/AGENTS.md`](../../AGENTS.md) §4):

| Castrarium file | Source path @ revision | License / copyright | Nature of reuse | Modifications | Reviewer |
|---|---|---|---|---|---|
| _none yet_ | | | | | |

Currently: no autobrr code ported yet — #240 only reserves the domain and registers this project;
see that issue for the planning status of actual implementation.
