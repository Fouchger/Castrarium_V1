# qBittorrent

- **Upstream:** https://github.com/qbittorrent/qBittorrent
- **License:** Dual-form, per upstream's `COPYING` file — source code is GPL-2.0-or-later; the
  binary/release distribution is GPL-3.0-or-later (it bundles GPL-3.0+ assets), with an OpenSSL
  linking exception granted by the copyright holders. See `COPYING`, `COPYING.GPLv2` and
  `COPYING.GPLv3` in the upstream repository for the authoritative text.
- **Copyright:** The qBittorrent project contributors.

## How Castrarium uses this project

Castrarium does **not** copy, modify, link against, or redistribute any qBittorrent source or
binary. Users run the official, unmodified qBittorrent Docker image (e.g. `linuxserver/qbittorrent`
or the upstream image) themselves, typically orchestrated by Castrarium's generated
`docker-compose` configuration (see `deploy/docker/`). Castrarium's download-client integration
(`internal/downloadclients/qbittorrent/`) talks to that container exclusively through
qBittorrent's documented WebUI HTTP API (adding/removing torrents, reading status/categories,
setting speed limits, etc.) — the same integration point qBittorrent publishes for any third-party
client.

Because no qBittorrent source is incorporated into Castrarium, none of qBittorrent's license
obligations attach to Castrarium's own code. This NOTICE exists to give credit and to document the
integration boundary clearly, as requested.

## Docker image usage

Castrarium's `deploy/docker/docker-compose.yml` references the official qBittorrent container
image by tag, unmodified. Castrarium does not fork, rebuild, or alter that image; it only
generates/writes configuration consumed by it (categories, save paths, connection settings) via
the WebUI API, and expects the container's traffic to be routed through the Gluetun VPN container
per the user's own setup.
