# ADR 0002: Castrarium does not bundle Prowlarr/Jackett's indexer definitions catalog

**Status:** Accepted
**Date:** 2026-12-17
**Issue:** #184 (Indexers: definitions catalog -- sourcing & license review before porting)

## Context

Prowlarr's real Add Indexer flow (confirmed live at `http://192.168.30.41:9696/`) lists hundreds
of known sites by name/protocol/privacy/category -- a "bundled definitions catalog" in the sense
AGENTS.md's attribution rules call out ("a non-trivial constant table... knowledge artifact").
#184 is the required review of that catalog's actual licensing before anything from it is ported,
per AGENTS.md's explicit instruction not to assume a repository's top-level `LICENSE` covers every
asset it ships.

The review required tracing the catalog to its *actual* source, not assuming it lives in
`Prowlarr/Prowlarr` itself just because that's the repo the Add-Indexer UI ships in.

## What was actually found (sources read this session, not recalled from training data)

1. **The catalog is not in `Prowlarr/Prowlarr` at all.** Reading
   `src/NzbDrone.Core/IndexerVersions/IndexerDefinitionUpdateService.cs` at
   `Prowlarr/Prowlarr` @ tag `v3.1.0.5799`, commit `b0b5774bf3bd594d0fb2dcd151495b5d034920ef`
   shows it's fetched at runtime over HTTP from `https://indexers.prowlarr.com/{branch}/{version}`,
   with a local disk-cache fallback -- not bundled in the Prowlarr/Prowlarr git repository or its
   build output. (Separately, `src/NzbDrone.Core/Indexers/Definitions/` in that same repo *does*
   contain ~56 hardcoded `.cs` indexer implementations, which genuinely are part of Prowlarr's own
   GPL-3.0 source -- those are unaffected by this ADR and remain governed by the existing
   `THIRD_PARTY_LICENSES/prowlarr/NOTICE.md`.)
2. **The hosted catalog's source is a separate repository, `Prowlarr/Indexers`, which has no
   `LICENSE` file at all.** Confirmed by listing its root tree directly
   (`.editorconfig, .gitattributes, .github, .gitignore, .yamllint, CONTRIBUTING.md, README.md,
   VERSIONS, definitions, requirements.txt, scripts` -- no `LICENSE`) and via the GitHub API's own
   license field, which reports `null` for that repository.
3. **`Prowlarr/Indexers`' own README states its definitions are synced from Jackett**, verbatim:
   "Prowlarr Cardigann Indexers are synced upstream with Jackett via the indexer-sync script in
   this repository... Syncs are automated daily via GitHub Actions." Jackett is not listed
   anywhere in Castrarium's `AGENTS.md`/`THIRD_PARTY_LICENSES/` as a project it draws from --  this
   review is the first time it surfaces as a real upstream in the provenance chain at all.
4. **Jackett (`Jackett/Jackett`) is licensed GPL-2.0, not GPL-2.0-or-later.** Confirmed via the
   GitHub API's license field (`GPL-2.0`, not `GPL-2.0+`), the raw `LICENSE` file (plain GPLv2
   text), the README's "License and Credits" section (no "or later" grant stated), and a sampled
   source file (`src/Jackett.Common/IndexerException.cs`, no per-file header at all, so nothing
   there grants a later version either).
5. **Individual definition files carry no license header of their own.** A sampled Jackett
   definition (`src/Jackett.Common/Definitions/1337x.yml`, one of 594 in that directory) is a
   plain YAML scraping-rule config with no attribution/license comment -- the only applicable
   grant is whatever the containing repository's blanket license is.

## Decision

**Castrarium does not port, bundle, or otherwise include the Prowlarr/Jackett indexer definitions
catalog, in any form, as part of this issue or any issue it unblocks.** This is not the
"hundreds of files is impractical to attribute individually" problem the issue's own draft
anticipated (option (a)) -- it's a harder blocker:

- GPL-2.0-**only** code is not license-compatible for direct inclusion into Castrarium's GPL-3.0
  codebase as a combined/derivative work, under the FSF's own GPL version-compatibility rules.
  GPL-3.0 can incorporate GPL-2.0-**or-later** code (this is exactly why `THIRD_PARTY_LICENSES/
  README.md` already notes qBittorrent's source as "GPL-2.0-or-later" when discussing it), but not
  GPL-2.0-only code, absent separate permission from Jackett's copyright holders. Nothing read this
  session establishes that permission.
- Even setting that aside, `Prowlarr/Indexers`' own redistribution of Jackett's content carries no
  license of its own to re-port *from* -- it is itself downstream of Jackett, not an independent
  source.

Castrarium instead relies on (a) its own, originally-authored Torznab/Newznab protocol clients
(`internal/indexers/torznab`, `internal/indexers/newznab`) implemented directly against the
published Torznab/Newznab API specs -- an open protocol, not copyrightable site-scraping logic,
so this was never a porting question to begin with -- and (b) letting a user add any
Torznab/Newznab-compatible indexer manually by supplying its URL and API key, the same way
Radarr/Sonarr/Prowlarr already let a user add a "Generic Torznab/Newznab" indexer today. This
covers the overwhelming majority of real indexers in practice, since essentially all Usenet
indexers and most private trackers already expose a Torznab/Newznab endpoint.

Supporting a site that does *not* expose Torznab/Newznab (requiring a Cardigann-style custom
scraper written against that site's own HTML/API) is explicitly out of scope for this decision. If
Castrarium ever wants that, it would be new, originally-authored Castrarium scraper logic per
site -- not a port of Jackett's or Prowlarr's -- and would need its own issue and its own review
of that one site's own terms of service, which is a different question from this ADR.

## Consequences

- #189 (Add/Edit Indexer CRUD) implements the mechanism for a user to add *any* Torznab/Newznab
  indexer by URL/API key; it does not need to consume a bundled definitions catalog, because there
  isn't one.
- Castrarium's Add Indexer flow will look materially different from Prowlarr's own (no searchable
  list of hundreds of known sites) -- a real, disclosed gap relative to the Prowlarr-equivalent
  framing in `AGENTS.md`, not an oversight.
- `THIRD_PARTY_LICENSES/prowlarr/NOTICE.md` records this review's outcome so it isn't silently
  re-litigated or reversed by a future contributor unaware of the GPL-2.0/3.0 incompatibility.
- Per #184's own acceptance criteria ("review output should be checked by a second person/session
  before the dependent CRUD issue starts consuming it"), this ADR and the linked PR should get a
  second look before #189 starts.
