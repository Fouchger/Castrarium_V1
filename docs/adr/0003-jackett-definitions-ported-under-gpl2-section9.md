# ADR 0003: Jackett's indexer definitions are ported, relying on GPL-2.0 §9's version fallback

**Status:** Accepted
**Date:** 2026-12-18
**Supersedes:** [ADR 0002](0002-indexer-definitions-catalog-not-ported.md)
**Issue:** #184 (original review), reopened per the administrator's direction

## Context

ADR 0002 reviewed Prowlarr's bundled indexer definitions catalog, traced it to Jackett
(`Jackett/Jackett`), found Jackett's `LICENSE` file states GPL-2.0 version 2 with no "or later"
grant anywhere the review could find, and concluded the catalog should not be ported into
Castrarium's GPL-3.0 codebase at all.

Re-reading GPL-2.0's own text more closely surfaced a clause ADR 0002 did not address: **Section
9** of the license, which governs exactly this situation --- what applies when the Program itself
doesn't pin a version:

> "If the Program specifies a version number of this License which applies to it and 'any later
> version', you have the option of following the terms and conditions either of that version or
> of any later version published by the Free Software Foundation. **If the Program does not
> specify a version number of this License, you may choose any version ever published by the Free
> Software Foundation.**"

Jackett's own source files carry no per-file copyright/license notice at all (checked a sampled
file, `src/Jackett.Common/IndexerException.cs` -- no header of any kind), and nothing in the
project's README states a version either. The only version-specific text anywhere in the
repository is the standalone `LICENSE` file, which is the FSF's own unmodified GPL-2.0 template
(including its own boilerplate suggestion text for how a project *could* word a version notice --
Jackett never actually customized or added that notice to its own files).

## Decision

**Castrarium reads Section 9's fallback as applying here**: because Jackett (the Program) does not
itself specify, in its own files, a version number of the license that applies to it, Castrarium
elects to treat Jackett's code as available under any version of the GPL ever published by the
FSF -- including GPL-3.0. On that basis, **Castrarium will port and rewrite Jackett's indexer
definitions into its own, originally-structured Go-based format**, under its own GPL-3.0 license,
with full attribution per the existing `AGENTS.md` porting rules.

This is a disclosed interpretation, not an uncontested fact. The more conservative reading --
that a repository's own `LICENSE` file is itself the project's version statement, GPL-2.0-only --
is the one GitHub's own license detector reports, and the one the wider open-source compliance
community defaults to. A community member already asked Prowlarr's maintainers (who sync this
same catalog) to clarify the license explicitly
([`Prowlarr/Indexers#1087`](https://github.com/Prowlarr/Indexers/issues/1087)); the issue was
closed by an automated bot for template non-compliance and never received a substantive answer
from anyone with authority over the copyright. Castrarium's administrator (Fouchger) has reviewed
this ambiguity, as presented, and directed that Castrarium proceed on the Section 9 reading. This
ADR records that decision and its basis plainly, so it is never mistaken for settled law by a
future contributor, and so the actual reasoning is visible to anyone auditing this project's
compliance posture later.

## Consequences

- `THIRD_PARTY_LICENSES/jackett/NOTICE.md` and `THIRD_PARTY_LICENSES/prowlarr/NOTICE.md` are
  updated to reflect this reversal, replacing ADR 0002's "reviewed, not used" framing.
- Porting proceeds under the ordinary `AGENTS.md` rules: each Go file translated from a Jackett
  definition carries the standard attribution header (upstream path, exact commit read, "Ported
  from Jackett... Originally licensed under GPL-2.0 (ported here under the GPL-2.0 §9 version
  fallback -- see ADR 0003)"). Given ~589 source files, provenance is tracked as **one ledger entry
  per batch** (grouped by the Jackett commit range each batch was translated from), per #184's own
  acceptance criteria allowing this grouping when per-file entries would be impractical -- not one
  row per site.
- This is tracked as its own epic with child issues for (a) the Go-based definition engine itself
  (originally-authored Castrarium code, not a port -- it is the *interpreter*, not the data) and
  (b) batches of the actual translated definitions, each independently reviewable.
- If this interpretation is ever challenged or the administrator reconsiders, ADR 0002's
  conservative position remains available as a fallback -- nothing here deletes that reasoning,
  only supersedes its conclusion.
