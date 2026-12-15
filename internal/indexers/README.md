# internal/indexers (Prowlarr-equivalent)

Indexer configuration (CRUD, capabilities), Torznab/Newznab protocol clients, and search fan-out/aggregation across configured indexers for the movies/series/music domains. See /THIRD_PARTY_LICENSES/prowlarr/NOTICE.md before porting any logic from Prowlarr here.

- torznab/ — Torznab protocol client
- newznab/ — Newznab protocol client
- indexer/ — indexer CRUD, capability model, search aggregation
