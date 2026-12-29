# Castrarium

Castrarium is a from-scratch Go + Next.js rewrite of [Jellyseerr](https://github.com/Jellyseerr/Jellyseerr)/[Overseerr](https://github.com/sct/overseerr) — a media request and discovery manager that sits in front of your Plex, Jellyfin or Emby server — extended with a Prowlarr-style Indexers module, a Radarr-style Movies library module, a Sonarr-style Series module, and built-in Downloaders (Gluetun VPN + qBittorrent) management, all inside one application, deployed with Docker Compose.

**The [wiki](https://github.com/Fouchger/Castrarium/wiki) is this project's source of truth for setup, features, architecture and workflow docs.** Start with the [user guide](https://github.com/Fouchger/Castrarium/wiki), or the [developer guide](https://github.com/Fouchger/Castrarium/wiki/Developer-Guide). This README only covers the quickest path to running it; everything else — [Production Deployment](https://github.com/Fouchger/Castrarium/wiki/Production-Deployment), [Local Development Setup](https://github.com/Fouchger/Castrarium/wiki/Local-Development-Setup), [Movies](https://github.com/Fouchger/Castrarium/wiki/Movies), [Indexers](https://github.com/Fouchger/Castrarium/wiki/Indexers), [Downloaders](https://github.com/Fouchger/Castrarium/wiki/Downloaders), [Settings](https://github.com/Fouchger/Castrarium/wiki/Settings), and the full [API Reference](https://github.com/Fouchger/Castrarium/wiki/API-Reference) — lives there.

## Quick install (Linux)

```bash
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
```

See [Production Deployment](https://github.com/Fouchger/Castrarium/wiki/Production-Deployment) for what this does, manual/advanced setup, environment variables, reverse proxy, and backups.

## Mounting a NAS for the library Folders (optional)

If your movies live on a network share rather than local disk, `scripts/setup-shared-drive.sh` is an optional helper that mounts an SMB/CIFS share on the host so it can be registered under [Settings > Folders](https://github.com/Fouchger/Castrarium/wiki/Folders):

```bash
sudo ./scripts/setup-shared-drive.sh
```

Not run by `install.sh`, and not needed if your movies already live under the install directory's `data/` folder.

## Documentation

[Target architecture](docs/design/target-architecture.md) (the agreed direction) · [Architecture](docs/architecture.md) (the code today) · [Development guide](docs/development.md) · [Media pipeline](docs/flowdiagrams/README.md) · [Testing](test/README.md)

## Metadata

[![TheTVDB](web/public/service_tvdb.svg)](https://thetvdb.com)

Metadata provided by [TheTVDB](https://thetvdb.com). Please consider adding missing information or subscribing.

## Contributing

See [Development Workflow](https://github.com/Fouchger/Castrarium/wiki/Development-Workflow) for the branching model, PR rules, and CI checks, and [Project Board](https://github.com/Fouchger/Castrarium/wiki/Project-Board) for how issues are tracked.
