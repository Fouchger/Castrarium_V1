# Prowlarr

- **Upstream:** https://github.com/Prowlarr/Prowlarr
- **License:** GPL-3.0 (verified 2026-12-25, `LICENSE` at repo root — byte-identical to
  Sonarr/Radarr/Lidarr/Readarr's standard FSF GPL-3.0 text, no filled-in copyright holder, no
  section 7 additional permissions/restrictions)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **Note:** upstream also has a `CLA.md` — that governs *contributing to* Prowlarr itself, and
  has no bearing on porting their already-published GPL-3.0 code into Castrarium.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns.

## Upstream reference

Ported from the `develop` branch at commit `3b8f0d5dffdf150ea70ae07db0c80c9fc3bce792` (latest release then: v3.2.1.5871),
read on 2026-12-27.

## What's been ported

Behaviour and layout translated to this project's React/Tailwind and Go; no file is copied verbatim.
Ported files carry a header comment naming this project and license. `internal/indexers/torznab.go`
predates the port and remains original.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| 2026-12-27 | `web/src/components/Indexers/{index,IndexerModals,ui,shared}.ts(x)` | `frontend/src/Indexer/{Index,Add,Edit,Info,Delete}` | #346 |
| 2026-12-27 | `web/src/components/Indexers/{Search,History,Stats}.tsx` | `frontend/src/{Search,History,Indexer/Stats}` | #346 |
| 2026-12-27 | `internal/indexers/{categories,feed}.go`, `internal/httpapi/indexer_prowlarr_handlers.go` | `NewznabStandardCategory`, the per-indexer `/{id}/api` endpoint | #346 |
