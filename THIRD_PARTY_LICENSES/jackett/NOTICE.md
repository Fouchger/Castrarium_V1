# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **License:** GNU General Public License v2.0 (GPL-2.0) — the plain version-2 text, as published
  in upstream's own `LICENSE` file. No "or (at your option) any later version" grant was found
  anywhere in that repository: not in the `LICENSE` file itself (only the FSF's own standard
  template text at the bottom, which is generic instructional boilerplate included in every copy
  of the GPL-2.0 license, not a statement Jackett customized to its own project), not in the
  README's "License and Credits" section, and not in any per-file header (Jackett's own source
  files carry no license header at all).
- **Copyright:** The Jackett project contributors.

## How Castrarium uses this project

**Castrarium does not use, copy, modify, link against, or redistribute any Jackett source code,
binary, or data.** Jackett surfaced during #184's licensing review of Prowlarr's bundled indexer
definitions catalog: that catalog turned out not to live in Prowlarr's own repository at all, but
to be synced from Jackett (confirmed by reading `Prowlarr/Indexers`' own README and sync tooling).
Having traced the provenance chain that far, Jackett itself was reviewed on its own terms as part
of the same investigation.

**Why it isn't used:** Jackett is licensed GPL-2.0 only, not GPL-2.0-or-later. GPL-2.0-only code is
not license-compatible for inclusion into Castrarium's GPL-3.0 codebase as a combined/derivative
work, under the FSF's own GPL version-compatibility rules — GPL-3.0 can incorporate GPL-2.0-**or-
later** code (see qBittorrent's own entry in this directory for an example), but not GPL-2.0-
**only** code, absent separate permission from the copyright holders. Nothing found during this
review establishes that permission. This is documented in full, with the complete evidence trail,
in [`/docs/adr/0002-indexer-definitions-catalog-not-ported.md`](../../docs/adr/0002-indexer-definitions-catalog-not-ported.md)
and summarized in [`../prowlarr/NOTICE.md`](../prowlarr/NOTICE.md).

Because no Jackett source, binary, or data is incorporated into Castrarium, none of Jackett's
license obligations attach to Castrarium's own code. This entry exists purely as an honest record
of a project Castrarium reviewed and chose not to reuse, so the question isn't silently
re-litigated by a future contributor unaware of the finding above. Castrarium does not run Jackett
(or Prowlarr) as an external dependency either — indexer support is built as Castrarium's own
originally-authored Torznab/Newznab protocol clients and manual add-by-URL, not by depending on
either project at runtime.
