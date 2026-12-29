# Design: books

Status: **proposed** · Issue: [#750](https://github.com/Fouchger/Castrarium/issues/750) ·
Based on: [target architecture](target-architecture.md), [download pipeline](download-pipeline.md),
[decision engine](decision-engine.md), [platform](platform.md) · Follows: [music](music.md)

## 1. Purpose, sources and status

A library of authors and books, as **ebooks and audiobooks side by side**, that is requested, searched for,
downloaded and filed.

| Part | Source |
|---|---|
| Behaviour and screens | **Readarr** `0b79d3000d`. Archived by its authors: behaviour only, no later fixes |
| Metadata design | **rreading-glasses** `a2939b625d` (read-through cache, batching, edition choice) |
| Metadata source | **Hardcover** GraphQL API (`https://api.hardcover.app/v1/graphql`) |

Nothing is built. Start: after the [team plan](../team/README.md) gate, stage 7, after music.

Readarr's metadata service is not used. rreading-glasses becomes the module `metadata/books` in app and worker.

Readarr monitors one edition of a book with one profile per author, so people run two instances for both formats.
Here each format has its own monitoring, profiles, root folder and edition, in one library.

## 2. Features

Read from Readarr `src/NzbDrone.Core`, `src/Readarr.Api.V1`, `frontend/src`. `Build` unless said.

| Area | Feature | Status |
|---|---|---|
| Library | Authors, books, editions, series, book files with parts | Build |
| Library | Add author or book; monitor All, Future, Missing, Existing, Latest, First, None; new items All, New, None; search on add | Build, per format |
| Library | Choose an edition; "any edition is OK"; add an edition by hand | Build, per format |
| Library | Metadata profiles: minimum popularity, skip missing date or ISBN, skip parts and sets, skip secondary series books, languages, minimum pages, ignored terms | Build |
| Library | Author and book index (posters, overview, table), bookshelf, author and book editors, move author, delete with exclusion | Build |
| Library | Series on the author page | Build |
| Files | Scan, unmapped files, library import, manual import, identification by ISBN, ASIN and tags | Build |
| Files | Rename and retag preview; audio tags, scrub, update covers, embed metadata; ebook metadata through Calibre | Build |
| Files | Naming: author folder, book format, tokens, part numbers, colon rules | Build |
| Files | Recycle bin, hardlinks, extra files, free space | Build (shared pipeline) |
| Calibre | Root folder as a Calibre content server, with format conversion | Build |
| Acquire | Interactive and automatic search, RSS, `release/push`, profiles, custom formats, discography releases, queue, history, blocklist, remote path mappings | Build on the shared engine and pipeline |
| Acquire | Usenet, other download clients | Not doing |
| Lists | Goodreads bookshelf, list, owned books, series | Build (section 3.7) |
| Lists | Hardcover lists and "want to read" | Build |
| Lists | LazyLibrarian, Readarr instance, exclusions | Build |
| Connect | All targets including Kavita and Subsonic; Goodreads shelf and owned-book updates | Build ([notifications](notifications.md)) |
| Views | Calendar, Wanted missing and cutoff unmet | Build |
| Requests | Request a book or author from Discover | Build (not in Readarr) |
| Migration | From Readarr and its forks | Build |
| API | Readarr API for outside tools | Build |
| System | Settings, tasks, backups, development settings (metadata source address) | [Platform](platform.md) and Settings > Metadata |
| System | Self-update | Not doing: Castrarium's updater replaces it |

Readarr has an `AllowFingerprinting` setting but no fingerprinting code for books, so there is nothing to port.
Its metadata page has no file consumers; images and `.opf` files are kept as extras.

## 3. Behaviour

### 3.1 Pipeline rules that apply

From [download-pipeline](download-pipeline.md): `download.media_type = book` with `author_id` and `download_book`,
which also records the **format**, so an ebook in flight does not block the audiobook. Import allow-lists: ebook
`.epub .kepub .mobi .azw3 .pdf`; audiobook `.m4b .mp3 .m4a .m4p .mp2 .aac .mp4a .ogg .oga .flac .ape .wav .wma
.alac .wavpack`; plus images, `.opf` and `.cue` as extras. Metadata is never written into a file a torrent is
seeding: import copies when writing is on, and re-tagging a hardlinked file writes a new copy and replaces the
library link.

### 3.2 Metadata (`metadata/books`)

The calls rreading-glasses serves (`internal/handler.go`), as Go methods: `Search`, `Work`, `Edition`, `Bulk`,
`ByISBN`, `ByASIN`, `Author`, `Series`, `AuthorChanged`, `Trending`.

| Rule | From |
|---|---|
| Ids are Hardcover ids: author, work (book), edition, series | `internal/hardcover.go` |
| A search that looks like an ISBN or ASIN looks it up; otherwise text search | `Search` |
| Primary author: first contribution with no role, "author" or "author/narrator". Translators, narrators, illustrators and editors are not authors | `bestAuthor` |
| Ebook default edition: the ebook edition, else cover, else physical. Audiobook default: the audio edition, else an edition with audio length. Same author only | Adapted from `bestHardcoverEdition`, which returns one edition and never reaches the audio one |
| An author's books are those where they are primary author, most rated first, in pages of 100, published records only (`book_status_id` 1) | `queries.graphql` |
| Cache: author 7 days, work 14, edition 28, series 14, not found 7, with jitter; serve stale and refresh behind | `internal/controller.go` |
| Batch queries into one request, at most one request a second, one in flight per key. Hardcover charges one call per top-level field, so the limiter counts fields: 60 a minute, 5,000 a day on the free plan, and no more than 10 in one request | `cmd/rghc/main.go`, `singleflight` |
| Keep useful editions only: the best per language, title and format, plus any a user looks up | `denormalizeEditions` |

- The cache is in Postgres; the limiter is shared in Redis.
- One Hardcover personal access token, set by the owner, encrypted and sent only to Hardcover, from the server
  only. Its expiry is chosen when it is made: the settings take that date (optional), and health warns 14 days
  before it and on an authentication failure.
- Hardcover's terms for the API: only the token owner's own data and public data; no user-owned data (libraries,
  reviews, ratings, lists) on a commercial or publicly accessible site; aggregate figures are labelled as
  Hardcover data; a site showing its images states a takedown policy; no training of public or commercial models.
- Without a token the Books section shows setup instructions and no metadata task runs.
- A refresh never deletes a book or edition that has files.

### 3.3 Formats and states

`format` is `ebook` or `audiobook`. Each author has, per format: monitored, new-item monitoring, quality profile,
metadata profile, root folder. Each book has, per format: monitored, chosen edition, any edition OK. A format can
be off for an author. A book is listed if either format's metadata profile allows it. Both formats may share a
root folder and author folder. Deleting one format never removes a folder which holds the other format's files;
only that format's recorded files go.

State is calculated per book **and format**: `unmonitored`, `unreleased`, `missing`, `cutoff unmet`, `partial`
(some parts of a multi-part audiobook), `complete`, with pipeline states on top. Views show both and filter by
format.

### 3.4 Release parsing, matching and rules

- Port `Parser/Parser.cs` and `QualityParser.cs` as `ParseBook`, tests first. The quality decides the format of a
  release.
- Match author (name, "Last, First", aliases) and title; year and edition terms separate duplicates. Ambiguity
  rejects.
- Rules: shared ones plus Readarr's `DecisionEngine/Specifications`: discography, early release, author and book
  requested, single book search, monitored book, deleted file. Each runs against the profile of the release's
  format.
- Qualities, lowest first (`Qualities/Quality.cs`): ebook Unknown Text, PDF, MOBI, EPUB, AZW3; audiobook Unknown
  Audio, MP3, M4B, FLAC. A quality profile belongs to one format. Size limits from the same file.
- Indexer categories: 7000 and sub-categories for ebooks, 3030 for audiobooks.

### 3.5 Identification and import

Port `MediaFiles/BookImport/Identification` with its cases.

1. Group files into books; read tags from EPUB, AZW3, MOBI, PDF and audio (`EpubTag`, `AzwTag`, `AudioTag.cs`).
2. Candidates by ISBN or ASIN, then author and title.
3. Weighted distance (`Distance.cs`): ISBN, ASIN, recording id 10; book id, wrong format, language 5; author,
   book, track title 3; source, tracks, track author and length 2; year, media count, track index 1; unmatched
   0.9, missing 0.6; country, publisher, catalogue number, disambiguation 0.5; ISBN or ASIN missing and format
   0.1.
4. Automatic only at book distance 0.20 or better (`CloseAlbumMatchSpecification.cs`), else `import_blocked`.

Multi-part audiobooks import all parts together with `part` and `part_count`; a set with a gap is blocked. A file
is removed only after its replacement is in place (invariant 3). An import never replaces a file of the other
format.

### 3.6 Calibre

A root folder can be a Calibre library on the user's Calibre content server (`Books/Calibre/CalibreProxy.cs`),
mounted at the same path. Settings: host, port, URL base, SSL, username, password, library, output formats, output
profile, and a Test button.

1. Upload the imported file (`cdb/add-book`). Calibre keeps its own copy, so the seeding file is untouched.
2. Set fields and cover (`cdb/set-fields`).
3. Convert to the output formats (`conversion/start`, `conversion/status`).
4. Embed metadata when enabled (`cdb/cmd/embed_metadata`).
5. Store `calibre_id` and the paths Calibre reports.

Deletes and format removal go through Calibre. Library import reads the existing Calibre library. Ebook metadata
writing (`write_book_tags` new, all, sync; `update_covers`; `embed_metadata`; the retag preview) works through
Calibre, as in Readarr. If Calibre is unreachable the import waits and retries.

### 3.7 Goodreads and Hardcover lists

| Source | How |
|---|---|
| Goodreads public shelf | The shelf's public feed; no key |
| Goodreads bookshelf, list, owned books, series; shelf and owned-book updates on import | The user's own Goodreads API key and secret, signed by us. Readarr signs through a Servarr service, which we do not call |
| Hardcover | "Want to read", a user's lists and other statuses, with the token; a matching notification marks books owned |

Goodreads ids from lists are matched by ISBN or ASIN, then title and author; unmatched entries are listed.

## 4. Data

| Table | Columns |
|---|---|
| `author` | `id`, `hardcover_id` unique, `goodreads_id`, `title_slug`, `name`, `sort_name`, `name_last_first`, `clean_name`, `aliases`, `overview`, `disambiguation`, `status` (`continuing`, `ended`), `born`, `died`, `hometown`, `genres`, `links`, `images`, `ratings`, `added_at`, `last_info_sync` |
| `author_format` | `author_id`, `format`, `monitored`, `monitor_new_items`, `quality_profile_id`, `metadata_profile_id`, `root_folder_id`, `path`; PK (`author_id`, `format`) |
| `book` | `id`, `author_id`, `hardcover_id` unique, `goodreads_id`, `title_slug`, `title`, `clean_title`, `release_date`, `genres`, `links`, `ratings`, `related_ids`, `added_at`, `last_info_sync` |
| `book_format` | `book_id`, `format`, `monitored`, `edition_id`, `any_edition_ok`, `last_search_at`; PK (`book_id`, `format`) |
| `book_edition` | `id`, `book_id`, `hardcover_id` unique, `goodreads_id`, `title_slug`, `format`, `isbn13`, `asin`, `title`, `language`, `overview`, `physical_format`, `disambiguation`, `publisher`, `page_count`, `audio_seconds`, `release_date`, `images`, `ratings`, `manual_add` |
| `book_series` | `id`, `hardcover_id` unique, `title`, `description`, `numbered`, `work_count`, `primary_work_count` |
| `book_series_link` | `series_id`, `book_id`, `position`, `series_position`, `is_primary` |
| `book_file` | `id`, `book_id`, `edition_id`, `format`, `relative_path`, `size`, `modified_at`, `date_added`, `quality`, `revision`, `release_group`, `scene_name`, `original_path`, `indexer_flags`, `media_info`, `calibre_id`, `part`, `part_count` |
| `book_metadata_profile` | `id`, `name`, `min_popularity`, `skip_missing_date`, `skip_missing_isbn`, `skip_parts_and_sets`, `skip_series_secondary`, `allowed_languages`, `min_pages`, `ignored` |
| `book_metadata_cache` | `key` PK, `value BYTEA`, `etag`, `fetched_at`, `expires_at` |
| `download_book` | `download_id`, `book_id`, `format` |

Shared tables gain book values ([data-model](data-model.md)): root folders (with Calibre settings and per-format
defaults), quality and other profiles, tags, history, blocklist, pending releases, import lists and exclusions,
remote path mappings, `unmapped_file` (with `media_type`), requests and quotas.

Settings: `book_settings` with the `NamingConfig.cs` fields, `write_book_tags`, `write_audio_tags`, `scrub_tags`,
`update_covers`, `embed_metadata`, `rescan_after_refresh`, `watch_folders`, `auto_unmonitor_downloaded`,
`create_empty_author_folders`, `delete_empty_folders`, `extra_extensions`, `file_date`, `metadata_url`,
`hardcover_token`, `goodreads_key`, `goodreads_secret`. Secrets encrypted.

Default names: folder `{Author Name}`; file `{Book Title}/{Author Name} - {Book Title}{ (PartNumber)}`.

## 5. API

### 5.1 Castrarium

Under `/api/v1/books` ([api-and-urls](api-and-urls.md)); ids are Hardcover ids; `format` is a parameter.

| Route | Does |
|---|---|
| `/authors`, `/authors/{id}`; `PUT, DELETE /authors/editor` | Authors |
| `/items`, `/items/{id}`; `PUT /items/monitor`; `PUT, DELETE /items/editor` | Books |
| `GET /items/{id}/editions`, `POST /editions` | Editions |
| `GET /series?authorId=`; `POST /bookshelf` | Series; bulk monitoring |
| `GET /search?term=`, `/authors/lookup`, `/items/lookup` | Metadata lookup |
| `/bookfiles` (GET, PUT bulk, DELETE bulk); `GET /rename`, `/retag`; `POST /commands`; `/manualimport`; `/unmapped` | Files and actions |
| `GET /releases?bookId=\|authorId=`, `POST /releases` | Interactive search and grab |
| `/metadataprofiles`, `/naming`, `/settings`, `POST /settings/test` | Settings; test token, Goodreads, Calibre |
| `/wanted/missing`, `/wanted/cutoff`, `/calendar` | Lists |
| `POST /migrate/readarr` | Section 8 |

### 5.2 Readarr compatibility

Readarr's `api/v1` with the same paths, payloads and `X-Api-Key`, every controller in `src/Readarr.Api.V1`, and
`/feed/v1/calendar/Readarr.ics`. A Readarr instance holds one format, so there are two views of the library:
`/readarr/api/v1` (ebooks) and `/readarr/audiobook/api/v1` (audiobooks). Unambiguous paths at the root
(`/api/v1/author`, `/api/v1/book`) show ebooks. `foreignAuthorId` and `foreignBookId` are Hardcover ids, as with
the Hardcover forks; lookups also accept recorded Goodreads ids.

## 6. Screens

Sonarr shell ([frontend](frontend.md)), updated live. Sidebar **Books**: Authors, Books, Bookshelf, Add New,
Library Import, Unmapped Files. Every list has a format filter; every book shows an ebook and an audiobook badge.

| Route | Screen and actions |
|---|---|
| `/books` | Author index: views, sort, filter, select; update, rescan, RSS, search, search missing |
| `/books/all` | Book index |
| `/books/shelf` | Bookshelf: monitoring per book and format |
| `/books/add` | Search author or book; choose formats, each with root folder and profiles; monitor, new items, tags, search |
| `/books/author/{id}` | Header, per-format monitoring and profiles, books and series; search, rename, retag, history, edit, delete |
| `/books/book/{id}` | Ebook and audiobook panels: edition, files and parts; search, interactive search, manual import, history |
| `/books/libraryimport` | Choose a folder, match authors and books to it, import in bulk |
| `/books/unmapped` | Unmapped files |
| Shared: Discover, Requests, Calendar, Activity, Wanted | Book rows with a media-type and format filter |
| Settings | Media management (naming, tags, Calibre root folders), Profiles (metadata), Quality, Import lists, Connect, Metadata (Hardcover token, source address, Goodreads keys) |

Readarr paths: `/authors`, `/books`, `/shelf`, `/add/search?term=`, `/unmapped` map to the rows above.
`/author/:titleSlug` and `/book/:titleSlug` carry Goodreads ids: they resolve through the stored `goodreads_id`
(filled by migration, lists and Hardcover where it gives them), otherwise they open Add New searching for the
slug's words.

## 7. Requests

A request is for a book or an author, choosing ebook, audiobook or both. Permissions: Request Books, Auto-approve
Books; quota counted per book and format. Status is calculated per format, and a book on the media server but not
in the library counts as available. Otherwise as [requests-and-users](requests-and-users.md).

## 8. Migration from Readarr

The owner enters the URL and API key of a Readarr or fork, and says whether it holds ebooks or audiobooks. A second
instance is added as the other format. A preview lists root folders, profiles, naming, tags, import lists,
exclusions, authors, books, monitoring, chosen editions, history and blocklist. Files are matched **in place**;
nothing is renamed, retagged or moved. Goodreads ids and title slugs are stored. Items with Goodreads ids are
matched to Hardcover by ISBN or ASIN, then author and title; unmatched ones are listed. Running it again adds only
what is new.

## 9. Jobs and events

Schedules are editable. There is no periodic search of all missing books; "Search missing" is manual.

| Task | Default |
|---|---|
| `books.refreshAuthors` (due authors, from cache first) | daily |
| `books.rescanFolders` | daily |
| `books.importLists` | 5 minutes, per-list minimum |
| `books.pruneMetadataCache` | daily |
| RSS sync, tracking, housekeeping, recycle bin, backup | shared |

Events: pipeline events with `mediaType: book` and `format`; `author.added`, `author.removed`, `book.removed`,
`book.retagged`. Consumers include media servers that hold books (Plex, Jellyfin, Kavita, Subsonic).

## 10. Acceptance tests

| # | Test |
|---|---|
| 1 | Recorded Hardcover responses give the expected author, work, editions and series; a translator is never the author |
| 2 | Adding an author with 1,000 books stays within the request limit and shows progress |
| 3 | Metadata profile (English, skip sets, minimum pages) filters the list; a book with a file is kept |
| 4 | EPUB with an ISBN imports without help; a wrong-language edition is blocked |
| 5 | M4B and 12-part MP3 audiobooks import; an 11-part set is blocked |
| 6 | One book monitored in both formats: both are grabbed and imported; upgrading one leaves the other |
| 7 | Writing tags leaves the seeding torrent at 100% on recheck |
| 8 | Calibre root: import uploads, converts and embeds; delete removes from Calibre |
| 9 | Readarr migration changes no file; an old `/author/:titleSlug` URL opens the author |
| 10 | Recorded Readarr API calls give the same shapes on both views |
| 11 | Expired token: health warns; the library stays browsable |
| 12 | A request for both formats is reported available per format |

## 11. Licences

rreading-glasses is GPL-3.0 and Go: files may be ported, with `NOTICE.md` rows
(`THIRD_PARTY_LICENSES/rreading-glasses`). Readarr is GPL-3.0.

## 12. Open items

Decisions for the user: None.

Checked on 2026-12-29 against the source of Hardcover's API documentation
(<https://github.com/hardcoverapp/hardcover-docs>, `src/content/docs/api/Getting-Started.mdx`): limits, token and
terms are as in 3.2. No rule on caching or attribution of book records was found. Hardcover's policy pages refused
an automated read.

To verify before building:

| # | Fact |
|---|---|
| 1 | Ask Hardcover whether an owner may paste their own token into a self-hosted app: the documentation says never to ask a user to, and recommends OAuth for apps that users sign in to. Read its policy pages |
| 2 | Goodreads ids: the schema has `book_mappings` (`platform`, `external_id`); confirm Goodreads is one of the platforms and how many books carry it |
| 3 | Which Goodreads public feeds and API calls still work, and that existing keys are still accepted |
