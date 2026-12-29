# Castrarium design

Everything we build, from the whole down to the detail. Read in this order.

| Level | Document | Answers |
|---|---|---|
| 1. Product | [product.md](product.md) | What is it, who uses it, what can it do |
| 2. System | [target-architecture.md](target-architecture.md) | Containers, sources of each function, frontend base |
| 2. System | [platform.md](platform.md) | Modules, processes, jobs, events, security, operations |
| 2. System | [data-model.md](data-model.md) | Tables, who owns them, what changes |
| 2. System | [api-and-urls.md](api-and-urls.md) | API conventions, routes, source-application URLs |
| 2. System | [frontend.md](frontend.md) | Shell, site map, every screen |
| 3. Area | [movies.md](movies.md) | Movie library (Radarr) |
| 3. Area | [series.md](series.md) | Series library (Sonarr) |
| 3. Area | [decision-engine.md](decision-engine.md) | Parsing, matching, rules |
| 3. Area | [profiles.md](profiles.md) | Quality, profiles, custom formats, languages |
| 3. Area | [download-pipeline.md](download-pipeline.md) | Grab, track, import, removal |
| 3. Area | [indexers.md](indexers.md) | Indexers, definitions, Cloudflare solver |
| 3. Area | [grabber.md](grabber.md) | IRC grab, cross-seed, seeding rules |
| 3. Area | [requests-and-users.md](requests-and-users.md) | Discover, requests, issues, users, media servers |
| 3. Area | [notifications.md](notifications.md) | Notifications and Connect |
| 3. Area | [subtitles.md](subtitles.md) | Subtitles (Bazarr) |
| 3. Area | [music.md](music.md) | Music (Lidarr) |
| 3. Area | [books.md](books.md) | Books (Readarr, rreading-glasses, Hardcover) |

Colour: [theme-purple.css](theme-purple.css), shown in [theme-preview.html](theme-preview.html).

## Rules for these documents

- `target-architecture.md`, `download-pipeline.md` and `decision-engine.md` are **agreed**. If another document
  disagrees with them, they win. #777 amends them; see the list below.
- The other documents are **proposed** until their pull request is merged, and agreed after that.
- Change a design by pull request, before the code that depends on it.
- A statement about an upstream application names the file it comes from, at the commit listed below.
- A statement about Castrarium today names the file in this repository.
- A choice nobody has made yet goes under "Open decisions", with a recommendation. It is not written as settled.
- The design describes the finished application. Current code does not limit it: differences are work to do.
- Upstream behaviour is kept in full. `Not doing` is only for Usenet, other download clients, playing media,
  4K duplicate libraries, other projects' private cloud services, an upstream's own self-updater, and analytics.

## Shape of an area document

1. Purpose, upstream source and commit, status.
2. Features: a table of every upstream feature with `Have`, `Partial`, `Build` or `Not doing` (with the reason),
   and the issue number where one exists.
3. Behaviour: the rules and workflows, detailed enough to build from.
4. Data: tables and columns.
5. API: routes.
6. Screens: pages, what is on each, actions.
7. Background jobs and events.
8. Acceptance tests.
9. Open decisions.

## Upstream sources

The commits these designs were written from.

| Application | Repository | Commit | Date |
|---|---|---|---|
| sonarr | Sonarr/Sonarr | `f8e9c8e6c3` | 2026-12-19 |
| radarr | Radarr/Radarr | `1652275184` | 2026-12-28 |
| prowlarr | Prowlarr/Prowlarr | `3b8f0d5dff` | 2026-12-24 |
| seerr | seerr-team/seerr | `262787e421` | 2026-12-28 |
| jackett | Jackett/Jackett | `59804b1318` | 2026-12-29 |
| autobrr | autobrr/autobrr | `a6a71cb5db` | 2026-12-28 |
| cross-seed | cross-seed/cross-seed | `15a20910c0` | 2026-12-12 |
| qbit_manage | StuffAnThings/qbit_manage | `79fcc89b97` | 2026-12-27 |
| bazarr | morpheus65535/bazarr | `5406d98d5e` | 2026-12-13 |
| lidarr | Lidarr/Lidarr | `f602526932` | 2026-12-20 |
| readarr | Readarr/Readarr | `0b79d3000d` | 2025-06-27 |
| rreading-glasses | blampe/rreading-glasses | `a2939b625d` | 2026-04-25 |

Code already ported from Radarr may name the earlier commit `720d80b`; `THIRD_PARTY_LICENSES` records each file.

## Changes to the agreed designs

Made by #777 so that the whole design works together. Approving its pull request approves these.

| Document | Change | Why |
|---|---|---|
| target-architecture | New `castrarium-controller`, the only Docker client, with fixed actions; `app` loses Docker access | The socket proxy cannot restrict what a new container mounts (#557), and nothing could restart qBittorrent after Gluetun |
| target-architecture | `app` makes the pre-migration backup at start-up; background commands live in a Postgres table | Backups must precede migrations; queued jobs were held only in Redis |
| target-architecture 3 | Cross-seed also runs in the worker | The worker injects (grabber design) |
| download-pipeline 2 to 6 | One path and one `library` interface for every media type | Completeness |
| download-pipeline 4 | Download media types `music`, `book` and `none` (unmanaged); sources `manual` and `filter` | Music, books, manual grabs and autobrr's add-to-client had no record |
| download-pipeline 5.4, invariant 2 | "After completion" for downloads with nothing to import; qbit_manage recycle bin and orphans under limits, deleted directly; optional removal of unregistered downloads | qbit_manage behaviour in full without risking library files |
| download-pipeline 5.5 | Deleting a title with its files removes its folder, unless it is a root folder or holds another title; a torrent inside it is first removed without its data | Radarr and Sonarr behaviour |
| download-pipeline 5.6 | cross-seed's recheck skip and partial matches, on copies only; a finished record is `imported` | cross-seed behaviour; the record had no final state |
| download-pipeline 5.7 | New: unmanaged downloads | As above |
| download-pipeline 5.5, 5.7, invariants 1 and 2 | Source-API file deletion behaves as upstream; unadopted unmanaged downloads end as `imported`; import scripts get a copy; "Remove failed" and the stall limit may remove never-imported data when turned on | Upstream behaviour without risking library or seeding files |
| download-pipeline 6 | Media-server-only titles count as available; manual status is kept until the next file change | Seerr behaviour |
| download-pipeline invariant 1 | Never write into a seeding file (copy instead); an opted-in category rule may move an unshared, non-library torrent to a folder outside every root folder | Tag writing would corrupt seeding data; qbit_manage categories |
| download-pipeline invariant 5 | Allowed extensions depend on the media type | Audio and ebooks could never be imported |
| decision-engine 7 | Movies may order by indexer flags (`preferIndexerFlags`, off by default) | Radarr behaviour |
| decision-engine | Music and books use the same stages and rule interface; other episode orders are stored beside aired numbering | Completeness; Sonarr behaviour |
| target-architecture | New `castrarium-scripts` container runs all user programs | app, worker and grabber hold the secret key and tokens, which a script could read |
| download-pipeline 5.1, invariant 1 | No add may write into an existing file; such a torrent gets its own folder or is refused | A different release with the same names would overwrite data |
| download-pipeline 5.5 | Protected folders: title paths below a root folder; root folders and recycle bin never overlap download or app folders | Deletion or bin clean-up could reach seeding data |
| download-pipeline 5.6 | Every file touching an unverified piece is copied, not linked | A same-size different file would be written through the link |

## Still open

### Decisions for the owner

| # | Question | Designed as | Recommendation |
|---|---|---|---|
| U3 | The owner has a TVDB project key. May released copies of Castrarium share it, or does each user bring their own? ([series](series.md)) | No key in the code or images; entered in settings, with an optional PIN | Do not ship it until TVDB agrees in writing: anyone could read it out of a public image |
| U4 | Radarr and Sonarr can import other file types the user lists (such as `.nfo`) from a download. Invariant 5 allows only video and subtitles | Invariant 5 unchanged: they are not imported | Allow a fixed list of non-executable types (`.nfo`, `.jpg`, `.png`, `.txt`, `.xml`) while "Import extra files" is on |

Settled: qBittorrent only runs behind Gluetun; Castrarium sends no analytics or error reports
([platform](platform.md)).

### State of the code

`Have`, `Partial` and `Build` describe `dev` at `75ff0db` (29 December 2026). The developer
[briefs](../team/README.md) carry the live status of each issue.

### Facts to check before building

Still unconfirmed: TVDB's price and terms for this app; Hardcover's policy pages and its view on pasted tokens;
FlareSolverr's `sessions.*` commands; Gluetun's control server routes. Each area document lists its own under
"Open items". The vendored subtitle library licences are checked and compatible ([subtitles](subtitles.md)).

No upstream application or part of Castrarium was run for these designs, so `Have` and `Partial` come from reading
code.

### Work with no issue yet

Open issues were checked by title and some bodies. Each of these needs one before it is built.

| Area | Work |
|---|---|
| Platform | Controller container; `command` table replacing the Redis queue; outbound proxy, certificate and host settings; URL base; OIDC; live screen updates; secret encryption; remote path mappings |
| Library | Stored episode and movie file records; stored calendar dates; alternative titles; availability delay; air times; paged and filtered Wanted; dropping movie "versions" |
| Pipeline | Media types `music`, `book`, `none`; per-type import extensions; copy-on-write tagging |
| Indexers and Grabber | Final URL from the solver; native indexers; application sync; source APIs; season packs from episodes; recycle bin and orphans |
| Requests and notifications | Request read, update and retry; Seerr importer; Connect back-off, Test all and full variables; request message links, posters and languages; 24 hour reset link |
| Source APIs | One base per source application ([api-and-urls](api-and-urls.md)) |
