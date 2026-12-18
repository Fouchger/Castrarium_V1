# ADR 0004: An optional second binary is allowed for a genuinely stateful, long-lived component

**Status:** Accepted
**Date:** 2026-12-18
**Issue:** #244

## Context

`AGENTS.md` framed Castrarium strictly as "one binary" from the start, and that's been true in
practice so far: `cmd/castrarium` serves the API and the web UI, and `internal/jobs` runs every
piece of background work (periodic indexer search/RSS sweeps, library scans, download-client
queue processing) as a scheduled task inside that same process.

That framing doesn't fit autobrr's planned domain (`internal/autobrr/`, scope reserved by #240):
autobrr reacts to IRC announce feeds in real time, which means holding an always-open IRC
connection for as long as Castrarium is running, with its own reconnect/backoff behavior. Running
that as a goroutine inside the main API binary has a real cost: every redeploy, config reload, or
crash/restart of the API server silently drops the IRC session too, even though nothing about the
web UI or REST API actually needed to restart.

## Decision

Castrarium remains **one codebase, one Go module, one database** — that part doesn't change, and
nothing here invites a Radarr/Sonarr/Lidarr-style split back into separate applications. But a
component may ship as its own additional binary (`cmd/<name>`) and its own
`deploy/docker/docker-compose.yml` service, built from this same repository, when **both** of the
following hold:

1. It holds a long-lived, stateful external connection (a socket that needs to stay open, not a
   periodic poll) — something `internal/jobs`'s scheduler doesn't fit, since that's built for
   scheduled/periodic work, not continuous connections.
2. It benefits from an independent process lifecycle — restarting/redeploying it shouldn't require
   restarting the API server, and vice versa.

This is an exception, not a new default. Anything that's actually just periodic or on-demand work
(another RSS sweep, another scheduled scan) still belongs in `internal/jobs` inside the main
binary — check that first before reaching for a new worker binary.

## Consequences

- `cmd/castrarium` remains the default, and the only binary most of Castrarium's domains need.
- autobrr's IRC listener (once its own implementation issues are filed) is expected to be the
  first real user of this exception — a `cmd/castrarium-autobrr`-style binary (naming TBD at
  implementation time), with its own `docker-compose.yml` service, sharing this repository's
  module, database connection config, and `internal/` packages exactly like `cmd/castrarium` does.
- Nothing in this ADR changes how Castrarium is licensed, distributed, or how `THIRD_PARTY_LICENSES/`
  attribution works — a second binary from the same module and license is not a new upstream
  dependency.
