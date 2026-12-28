# Castrarium pipeline architecture

Status: living document · last reviewed 2026-12-25 ([#284](https://github.com/Fouchger/Castrarium/issues/284)) · tracked by [#265](https://github.com/Fouchger/Castrarium/issues/265)

> A dated design snapshot. For the current flow diagrams see the [wiki](https://github.com/Fouchger/Castrarium/wiki/Flow-Diagrams). The agreed direction is the [target architecture](../design/target-architecture.md), which replaces this reference design.

This directory documents the full media pipeline — Plex, Discover/Request, Movies and
Series management, Indexers, and qBittorrent/Gluetun — as it exists in Castrarium today,
compares it against a reference architecture built from the real Seerr/Radarr/Sonarr/
Prowlarr/Byparr/qBittorrent/Gluetun ecosystem, and tracks the gaps between the two as
GitHub issues.

It exists because Castrarium merges what upstream is several cooperating applications into
one codebase. That merge is deliberate (see the project's `CLAUDE.md`), but it means the
boundaries and responsibilities that the upstream tools get for free — a shared indexer
layer, a single owner of "do we have this file," an explicit import step — have to be
designed in rather than inherited. This document is that design reference.

The system overview is in [architecture](../architecture.md).

## Contents

1. [Current state](01-current-state.md) — what Castrarium's pipeline actually does today,
   confirmed against the code, not the intended design.
2. [Reference architecture](02-reference-architecture.md) — the "perfect world" shape,
   modelled on Seerr/Radarr/Sonarr/Prowlarr/Byparr/qBittorrent/Gluetun/Plex as one logical
   stack, and the design principles it embodies.
3. [Tier details](03-tier-details.md) — granular, per-tier behaviour specs: what exists,
   what's partial, what's missing, with file references.
4. [Data model](04-data-model.md) — the entity relationships a "perfect world"
   implementation needs, from request to file on disk.
5. [Gap analysis](05-gap-analysis.md) — the differences between current and reference
   state, each tied to a tracking issue.

## How this was produced

The current-state findings came from four parallel, read-only code-review passes over
`internal/plexsync`, `internal/httpapi` (discover/request/movies/series/grab/download
monitor), `internal/autosearch`, `internal/cardigann`, `internal/qbittorrent`, and
`internal/dockerctl`, each required to cite file:line evidence rather than describe the
intended design. The reference architecture reflects the well-known "servarr stack"
composition pattern (Radarr/Sonarr delegating indexer management to Prowlarr, Prowlarr
delegating Cloudflare handling to a FlareSolverr-compatible solver, both delegating
downloads to qBittorrent behind a VPN), not Castrarium-specific research.

## Related work

- [#245](https://github.com/Fouchger/Castrarium/issues/245) / PR [#254](https://github.com/Fouchger/Castrarium/pull/254) — Cardigann + cfsolver wired into indexer search.
- [#258](https://github.com/Fouchger/Castrarium/pull/258) — series automatic search, grab, and completion detection (mirrors the movie pipeline). Closed the series-parity gap this document originally flagged; see the gap analysis for what it did and did not cover.
- [#177](https://github.com/Fouchger/Castrarium/issues/177) — notification setup guide wiki corrections (same "verify against real code before documenting" discipline this document follows).
