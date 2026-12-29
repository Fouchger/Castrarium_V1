# Product overview

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777)

## 1. What Castrarium is

One self-hosted application that lets a household ask for something and get it: discover, request, search,
download through a VPN, file it into a library, and tell the media server. It replaces the stack of separate
applications that does this today, with one sign-in, one database, one library and one look.

It does not play media. Plex, Jellyfin and Emby do that and stay outside.

## 2. What it replaces

| Instead of running | Castrarium provides | Design |
|---|---|---|
| Seerr | Discover, requests, users | [requests-and-users](requests-and-users.md) |
| Radarr | Movies | [movies](movies.md) |
| Sonarr | Series | [series](series.md) |
| Prowlarr, Jackett, FlareSolverr | Indexers and the Cloudflare solver | [indexers](indexers.md) |
| autobrr, cross-seed, qbit_manage | The Grabber and seeding rules | [grabber](grabber.md) |
| Bazarr | Subtitles | [subtitles](subtitles.md) |
| Lidarr | Music | [music](music.md) |
| Readarr | Books | [books](books.md) |

qBittorrent, Gluetun, PostgreSQL, Redis and the Docker socket proxy run unmodified beside it
([target architecture](target-architecture.md), section 2).

## 3. Who uses it

| Person | Wants | Can |
|---|---|---|
| Owner | A stack that installs and updates itself and never loses a file | Everything, including downloaders, Docker and backups |
| Manager | To keep the library in order | Approve requests, edit the library, search and grab |
| Member | To find something and ask for it | Discover, request, report a problem, see progress |

These are uses, not fixed roles: permissions are granted one by one, as in Seerr.

## 4. The core journey

```mermaid
flowchart LR
  A[Discover or search] --> B[Request]
  B --> C{Approved?}
  C -- yes --> D[Added to library, monitored]
  D --> E[Search or RSS finds a release]
  E --> F[Rules pick one]
  F --> G[qBittorrent behind the VPN]
  G --> H[Import and rename]
  H --> I[Media server refresh]
  I --> J[Requester told it is available]
```

Other ways in: interactive search, an IRC announce from the Grabber, adding straight to the library, or importing
files already on disk. All of them go through the same [rules](decision-engine.md) and the same
[pipeline](download-pipeline.md).

## 5. What must always be true

1. No automatic action deletes or replaces a file the user would miss
   ([safety invariants](download-pipeline.md)).
2. Downloads go only through the VPN. If it is down, nothing is sent.
3. The library says what we have. Requests, badges and media servers follow it.
4. A restart or a crash loses nothing.
5. Every decision can be explained: why this release, and why not that one.
6. A link that worked in the source application works here.

## 6. Not in scope

Usenet; a second download client; playing or transcoding media; separate 4K copies of the same title;
sending analytics or error reports.

## 7. How we get there

1. Movies and series are made safe and reliable.
2. The Sonarr 5 look, in purple, one area at a time.
3. Subtitles, then music, then books.

The order, owners and the finish test for each part are in [the team plan](../team/README.md).
