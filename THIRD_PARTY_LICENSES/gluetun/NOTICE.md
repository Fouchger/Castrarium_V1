# Gluetun

- **Upstream:** https://github.com/qdm12/gluetun
- **License:** MIT License — full text at [`../MIT.txt`](../MIT.txt)
- **Copyright:** qdm12 and Gluetun contributors (see the upstream repository's own `LICENSE` file
  for the authoritative copyright holders)

## How Castrarium uses this project

Castrarium does **not** copy, modify, or redistribute any Gluetun source or binary. Users run the
official, unmodified Gluetun Docker image (`qmcgaw/gluetun`) themselves, typically orchestrated by
Castrarium's generated `docker-compose` configuration (see `deploy/docker/`), with the download
client (qBittorrent) configured to route its network traffic through that container (`network_mode:
service:gluetun` or equivalent). Castrarium's VPN-management integration
(`internal/vpn/gluetun/`) talks to that container through Gluetun's documented HTTP control
server API (checking connection/VPN status, public IP, port-forwarding state, etc.) and by
generating the environment-variable configuration Gluetun itself reads at startup — the same
integration points Gluetun publishes for any third-party supervisor.

Because no Gluetun source is incorporated into Castrarium, MIT's (minimal) obligations are
satisfied by this NOTICE crediting the project and preserving its license text in this directory.

## Docker image usage

Castrarium's `deploy/docker/docker-compose.yml` references the official Gluetun container image
by tag, unmodified. Castrarium does not fork, rebuild, or alter that image; it only generates the
environment configuration Gluetun consumes and reads back its control-server API.
