# appdata

Docker container data for Castrarium's own local dev stack (`deploy/docker/docker-compose.dev.yml`),
bind-mounted here instead of named Docker volumes specifically so it's just a folder on the host --
easy to back up, easy to inspect, easy to wipe and start clean.

**Nothing under this folder is committed to git** (see `.gitignore` at the repo root) -- it's
runtime data, not source. Only this README and each subfolder's `.gitkeep` (so the folder
structure itself exists in a fresh checkout) are tracked.

| Subfolder | Holds |
|---|---|
| `postgres/` | Postgres's data directory (`/var/lib/postgresql/data` in the container) |
| `redis/` | Redis's data directory (`/data` in the container) -- RDB snapshots |

Future subfolders (`gluetun/`, `qbittorrent/`) land with the Downloaders milestone, once
`deploy/docker/` grows a full production compose file alongside this dev-only one.

To back up: stop the stack (`docker compose -f deploy/docker/docker-compose.dev.yml down`, no
`-v` needed since this isn't a named volume) and copy this folder. To start clean: stop the
stack and delete the relevant subfolder's contents (keep the `.gitkeep`).
