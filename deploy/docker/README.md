# deploy/docker

Dockerfile for the Castrarium binary, plus docker-compose.yml wiring Castrarium together with Postgres, Redis, and the externally-run, unmodified Gluetun and qBittorrent images. See /THIRD_PARTY_LICENSES/gluetun and /THIRD_PARTY_LICENSES/qbittorrent for the integration boundary — Castrarium never builds a custom image derived from theirs.
