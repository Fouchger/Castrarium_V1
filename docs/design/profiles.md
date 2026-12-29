# Design: quality, profiles, custom formats and languages

Status: **proposed** ([#777](https://github.com/Fouchger/Castrarium/issues/777))

## 1. Purpose and source

What the user can set to say which releases are wanted: quality definitions, quality profiles, custom formats, delay
and release profiles, and languages. The stages that apply them, the rule interface and the release order are in the
[decision engine](decision-engine.md); waiting releases are in the [download pipeline](download-pipeline.md).

Movies follow Radarr `1652275184`, series follow Sonarr `f8e9c8e6c3`. Paths below are under `src/NzbDrone.Core/`
unless they say otherwise. Music and books use the same tables, screens and matching; their quality lists and
defaults are in [music](music.md) and [books](books.md).

## 2. Features

| Feature | State | Detail | Issue |
|---|---|---|---|
| Quality profiles per media type: order, allowed, groups, upgrades, cutoff | Partial | `models/quality_profile.go`; 17 qualities, no group ids | |
| Upstream's full quality lists and default profiles | Build | 3.1, 3.2 | |
| Custom format scores in profiles (minimum, upgrade until, increment) | Build | 3.3 | #615 |
| Movie profile language | Build | 3.8 | #615 |
| Size limits per quality | Partial | On profile items only; no definitions | #745 |
| Quality definitions: titles, sizes, reset | Build | 3.1 | #745 |
| Custom formats: all conditions, test, clone, bulk edit, import, export | Build | 3.5 | #615 |
| Upgrade rules including revisions and format scores | Partial | Quality only; per item only | |
| Propers and repacks setting | Partial | Verify every value | |
| Season pack upgrade (`all`, `threshold`, `any`) | Partial | [series](series.md) | |
| Delay profiles: order, tags, delay, bypasses | Partial | No score bypass; rejects instead of holding | |
| Release profiles: must and must not contain, indexers, tags, air date, season packs | Partial | `models/grab_profiles.go`; verify air date and season pack rules | |
| Languages: parse, indexer multi-languages, rules, store on files | Partial | Parser ported; no rules | #615 |
| Source APIs for all of the above (Radarr v3, Sonarr v3 and v5) | Build | 5 | |
| Usenet delay, preferred protocol, usenet bypass | Not doing | No Usenet; fields served empty | |
| Sonarr language profiles | Not doing | Removed upstream; the fixed stub is served ([series](series.md)) | |

## 3. Behaviour

### 3.1 Qualities and quality definitions

A quality is a fixed, built-in value: source, resolution, modifier. The revision (version, REAL, repack) is separate
and travels with the file. Castrarium stores one **name** per quality; each source API has its own id (and Sonarr its
own name for remuxes). Names already stored keep their values.

| Name (Radarr id / Sonarr id) |
|---|
| Unknown (0/0), SDTV (1/1), DVD (2/2), HDTV-720p (4/4), HDTV-1080p (9/9), HDTV-2160p (16/16), Raw-HD (10/10) |
| WEBDL-480p (8/8), WEBDL-720p (5/5), WEBDL-1080p (3/3), WEBDL-2160p (18/18) |
| WEBRip-480p (12/12), WEBRip-720p (14/14), WEBRip-1080p (15/15), WEBRip-2160p (17/17) |
| Bluray-480p (20/13), Bluray-576p (21/22), Bluray-720p (6/6), Bluray-1080p (7/7), Bluray-2160p (19/19) |
| Remux-1080p (30/20 as "Bluray-1080p Remux"), Remux-2160p (31/21 as "Bluray-2160p Remux") |
| Movies only: WORKPRINT (24), CAM (25), TELESYNC (26), TELECINE (27), DVDSCR (28), REGIONAL (29), DVD-R (23), BR-DISK (22) |

Default order, worst first (brackets are default groups, WEB-DL and WEBRip of one resolution):

- **Movies:** Unknown, WORKPRINT, CAM, TELESYNC, TELECINE, REGIONAL, DVDSCR, SDTV, DVD, DVD-R, [WEB 480p],
  Bluray-480p, Bluray-576p, HDTV-720p, [WEB 720p], Bluray-720p, HDTV-1080p, [WEB 1080p], Bluray-1080p, Remux-1080p,
  HDTV-2160p, [WEB 2160p], Bluray-2160p, Remux-2160p, BR-DISK, Raw-HD.
- **Series:** Unknown, SDTV, [WEB 480p], DVD, Bluray-480p, Bluray-576p, HDTV-720p, HDTV-1080p, Raw-HD, [WEB 720p],
  Bluray-720p, [WEB 1080p], Bluray-1080p, Remux-1080p, HDTV-2160p, [WEB 2160p], Bluray-2160p, Remux-2160p.

A **definition** (one per quality and media type) has a display title, used by the `{Quality Title}` naming token, and
minimum, preferred and maximum size in MB (1,048,576 bytes) per minute of runtime. Empty maximum or `0` means no
limit; empty preferred means "largest first".

| | Movies | Series |
|---|---|---|
| Where the sizes are | The definition | Each series profile item. The definition page edits titles only |
| Slider range | 0 to 2000 | 0 to 1000 |
| Order check | minimum ≤ preferred ≤ maximum | The same |
| Sonarr v3 `PUT qualitydefinition` with sizes | n/a | Writes them to that quality in every series profile |

Default sizes (minimum/maximum, `-` no limit). Movies: preferred 95 and `0/100` up to WEB 1080p; `0/-` with no
preferred from Bluray-1080p up. Series (preferred 95 everywhere):

| Series qualities | Min/max |
|---|---|
| Unknown | 1/199.9 |
| SDTV, WEB 480p, DVD, Bluray-480p, 576p | 2/100 |
| HDTV-720p / HDTV-1080p / Raw-HD | 3/125, 4/125, 4/- |
| WEB 720p / Bluray-720p and WEB 1080p / Bluray-1080p | 3/130, 4/130, 4/155 |
| HDTV-2160p | 35/199.9 |
| Remux-1080p, other 2160p | 35/- |

Missing definitions are added at start-up and unknown ones removed. Reset restores sizes (movies) and, if ticked,
titles.

A movie profile item may also hold its own sizes, which override the definition. Only migrated Castrarium profiles
have them; the profile editor shows them under Show advanced and can clear them.

### 3.2 Quality profiles

| Field | Rule |
|---|---|
| `name` | Required, unique per media type |
| `items` | Ordered worst first. Each is a quality or a group (`id` from 1000, `name`, members). Every quality of the media type appears exactly once; a group has at least two members and a unique name; at least one item is allowed |
| `upgradeAllowed` | Off: nothing replaces a file except a proper or repack (3.4) |
| `cutoff` | An allowed item or group. Upgrading by quality stops when the file reaches it |
| `minFormatScore` | A release scoring less is rejected |
| `cutoffFormatScore` | "Upgrade until custom format score" |
| `minUpgradeFormatScore` | "Minimum increment", at least 1, default 1 |
| `formatItems` | One score (any integer, default 0) for **every** custom format of the media type |
| `language` | Movies only: Any, Original (default) or one language (3.8) |

Saving is refused if the minimum score cannot be reached (the sum of positive scores and the highest score are both
below it). Qualities in one group rank equally; their order inside the group only breaks ties for the preferred size.

Default profiles, created when a media type has none (allowed qualities; cutoff):

| Profile | Movies | Series |
|---|---|---|
| Any | All except Unknown and Raw-HD; Bluray-480p | SDTV to Bluray-1080p except Unknown, Raw-HD, remux; SDTV |
| SD | Pre-release, SDTV, DVD, 480p and 576p; Bluray-480p | SDTV, DVD, 480p and 576p; SDTV |
| HD-720p | HDTV, WEB, Bluray 720p; Bluray-720p | The same; HDTV-720p |
| HD-1080p | HDTV, WEB, Bluray, Remux 1080p; Bluray-1080p | HDTV, WEB, Bluray 1080p; HDTV-1080p |
| Ultra-HD | HDTV, WEB, Bluray, Remux 2160p; Remux-2160p | HDTV, WEB, Bluray 2160p; HDTV-2160p |
| HD - 720p/1080p | HD-720p and HD-1080p; Bluray-720p | The same without remux; HDTV-720p |

`is_default` only preselects a profile in add and request dialogs. A profile cannot be deleted while a title,
collection, import list, root folder default, request default or override rule uses it; the message says which.

### 3.3 Format score

A release's or file's score in a profile is the sum of the scores of every custom format that matches it. Nothing is
stored per file: matches are worked out from the current definitions, so editing a format or score re-judges the
library. The score is shown in interactive search, queue, history, blocklist and file lists.

Adding a format adds it to every profile of that media type with score 0. Deleting one removes it; a profile left
with no formats has `minFormatScore` 0, `cutoffFormatScore` 0 and `minUpgradeFormatScore` 1.

### 3.4 Upgrades

One function (`DecisionEngine/Specifications/UpgradableSpecification.cs`) judges a candidate against a file, against
a queued download and at import. First match wins:

| # | Condition | Result |
|---|---|---|
| 1 | Better quality and the file is below the cutoff | Upgrade |
| 2 | Worse quality | Reject: better quality exists |
| 3 | Newer revision (REAL first, then version) and the setting is not "do not prefer" | Upgrade |
| 4 | Upgrades not allowed | Reject |
| 5 | Older revision and the setting is not "do not prefer" | Reject |
| 6 | Better quality (so the cutoff is met) | Reject: quality cutoff met |
| 7 | Format score not higher than the file's | Reject |
| 8 | File's score already at or above `cutoffFormatScore` | Reject: format cutoff met |
| 9 | Higher by less than `minUpgradeFormatScore` | Reject |
| 10 | Otherwise | Upgrade |

Before this, a file whose cutoffs are both met is skipped: quality at or above the cutoff (with upgrades off, the
cutoff is the first allowed item) **and** score at or above `cutoffFormatScore` (with upgrades off,
`minFormatScore`). A newer revision of the same quality counts as below the cutoff. Wanted > Cutoff unmet looks at
quality only, as upstream.

**Propers and repacks** (Media management, per media type): `preferAndUpgrade` (default), `doNotUpgrade` (ranked and
grabbed by search, never auto-downloaded as a replacement), `doNotPrefer` (revision ignored; use custom formats).
A revision upgrade is the same quality only. A repack must be from the file's release group, and both groups must be
known. On RSS, a proper for a file older than 7 days is rejected.

**Season packs** (series): Sonarr's `seasonPackUpgrade` of `all` (default), `threshold` (percentage, default 100) or
`any`: the share of the pack's episodes that are missing or upgradable must reach it.

**Size checks:** runtime × minimum and runtime × maximum. A release of unknown size passes. Movies with no runtime
use 110 minutes. Series add up episode runtimes, falling back to the series runtime; if that is 0, 45 minutes applies
to first-season episodes aired within 24 hours of the first, else the release is rejected. Specials are not size
checked. The separate indexer option `maximumSize` (MB, 0 off) caps any release.

### 3.5 Custom formats

A format has a `name` (unique per media type), `includeCustomFormatWhenRenaming` (adds it to the `{Custom Formats}`
token) and one or more conditions. Each condition has a `name` (required), `implementation`, `negate`, `required` and
`fields`.

**Matching:** negate is applied to each condition first. Conditions are grouped by type. A type group passes when no
`required` condition in it is false **and** at least one condition is true. The format matches when every group passes.
So conditions of one type are alternatives, different types must all hold.

| Implementation | Fields | True when | Movies | Series |
|---|---|---|---|---|
| `ReleaseTitleSpecification` | `value` regex | It matches the release title (movies: the simplified title, with the film's own title removed) or the file name | yes | yes |
| `ReleaseGroupSpecification` | `value` regex | It matches the release group | yes | yes |
| `EditionSpecification` | `value` regex | It matches the parsed edition | yes | no |
| `LanguageSpecification` | `value` language id, `exceptLanguage` | The languages contain it; with `exceptLanguage`, contain any other. "Original" means the title's original language | yes | yes |
| `IndexerFlagSpecification` | `value` flag | The release or file has the flag | yes | yes |
| `SourceSpecification` | `value` source | Quality source equals | yes | yes |
| `ResolutionSpecification` | `value` 0, 360, 480, 540, 576, 720, 1080, 2160 | Resolution equals | yes | yes |
| `QualityModifierSpecification` | `value` modifier | Modifier equals | yes | no |
| `SizeSpecification` | `min`, `max` GB | `min` < size ≤ `max` (max must exceed min) | yes | yes |
| `YearSpecification` | `min`, `max` | Parsed year, else the film's, is within, inclusive | yes | no |
| `ReleaseTypeSpecification` | `value` type | Release type equals | no | yes |

Music and books: release title, release group, size and indexer flag only.

Enum values (the numbers are part of the JSON, and differ between the applications):

| Enum | Movies (Radarr) | Series (Sonarr) |
|---|---|---|
| Source | 0 unknown, 1 CAM, 2 telesync, 3 telecine, 4 workprint, 5 DVD, 6 TV, 7 WEBDL, 8 WEBRip, 9 Bluray | 0 unknown, 1 television, 2 television raw, 3 web, 4 WEBRip, 5 DVD, 6 Bluray, 7 Bluray raw |
| Modifier | 0 none, 1 regional, 2 screener, 3 Raw-HD, 4 BR-DISK, 5 remux | |
| Indexer flag | 1 freeleech, 2 halfleech, 4 double upload, 8 PTP golden, 16 PTP approved, 32 internal, 64 AHD internal, 128 scene, 256 freeleech75, 512 freeleech25, 1024 AHD user release, 2048 nuked | 1 freeleech, 2 halfleech, 4 double upload, 8 internal, 16 scene, 32 freeleech75, 64 freeleech25, 128 nuked, 256 subtitles |
| Release type | | 0 unknown, 1 single episode, 2 multi-episode, 3 season pack, 4 multi-season pack |

Regular expressions are .NET syntax, case-insensitive, run with `regexp2` and the parser's timeout
([decision engine](decision-engine.md) 3). A pattern that does not compile is refused on save.

For a file already on disk the release title is the scene name, else the original file name, else the current one;
flags, languages, group, quality, size and release type come from its stored record.

**Schema and presets.** `GET /customformat/schema` returns every condition type of the media type with its fields and
presets: x264, x265, Simple Hardcoded Subs, Hardcoded Subs, Surround Sound, Preferred Words, and every condition of
every existing format (named `Format: condition`). Patterns are ported from `CustomFormatController`.

**JSON import and export.** The same document as Radarr and Sonarr, so published formats (such as TRaSH Guides) paste
in unchanged:

```json
{
  "name": "Example",
  "includeCustomFormatWhenRenaming": false,
  "specifications": [
    { "name": "x265", "implementation": "ReleaseTitleSpecification", "negate": false, "required": true,
      "fields": { "value": "(x|h)\\.?265" } }
  ]
}
```

Export omits `id`, `implementationName` and `infoLink`. Import accepts `fields` as an object or as the API's
`[{name, value}]` array, ignores unknown top-level keys, and refuses an unknown implementation or field, naming it
(so a movie-only condition cannot be imported for series). Import fills the editor; nothing is saved until Save.

### 3.6 Delay profiles

| Field | Rule |
|---|---|
| `tags` | Required, and unused by any other profile. The default profile has none and cannot be deleted |
| `order` | Drag to reorder; the default stays last |
| `enableTorrent` | Off: titles with these tags are never grabbed automatically (upstream's "only Usenet"). Always on for the default |
| `torrentDelay` | Minutes, 0 or more |
| `bypassIfHighestQuality` | No wait for the best allowed quality of the profile |
| `bypassIfAboveCustomFormatScore`, `minimumCustomFormatScore` | No wait for a release scoring at least this |

A title uses the first profile by order that shares a tag with it, else the default.

A release is accepted at once if the delay is 0, the search was started by a user, a bypass applies, or it is a
newer revision of the file's quality (with `preferAndUpgrade`). Otherwise it is accepted when its publish age reaches
the delay, or when the oldest waiting release for the same title or episodes has. Until then it is a temporary
rejection, so it becomes a pending release; when the wait ends the best waiting release by the normal order is
grabbed.

### 3.7 Release profiles

| Field | Rule |
|---|---|
| `name`, `enabled` | Name optional |
| `required` | For **each** applying profile that has terms, the title must contain at least one |
| `ignored` | Any match rejects |
| `indexerIds` | Empty means all. Series: several. Movies: one or all |
| `tags` | Empty means all titles |
| `excludedTags` | Series only; a title with one is skipped. A tag cannot be in both lists |
| `airDateRestriction`, `airDateGracePeriod` | Series only; hours |
| `allowSeasonPackWithoutAllEpisodesAired` | Series only |

A term is a case-insensitive substring, or a regular expression written `/pattern/flags` (flags `imsxn`). Blank terms
are refused. A profile needs a required or ignored term, or (series) one of the two series options.

- **Air date:** take the applying profile with the restriction on and the largest grace. Reject if any episode has no
  air date or the release was published before air date plus grace.
- **Season packs:** a pack with an episode that has no air date or airs more than 24 hours from now is rejected,
  unless every applying profile allows it (and at least one applies).

If deleting an indexer empties a profile's `indexerIds`, the profile is disabled rather than widened to all.

### 3.8 Languages

Each release, file, history and blocklist row has a list of languages. Castrarium numbers them as Radarr does
(1 English to 58 Irish), adds Sonarr's Azerbaijani, Uzbek and Malay as 59 to 61, and uses -1 Any and -2 Original.
Each source API translates to its own ids by name (the lists differ above 25).

Languages of a release, in order (`Download/Aggregation/Aggregators/AggregateLanguages.cs`):

1. Those the indexer supplies, else those parsed from the name, ignoring language words that belong to the film or
   episode title.
2. If the name says multi-language, add the indexer's `multiLanguages` setting ([indexers](indexers.md)).
3. If nothing but Unknown, the title's original language.
4. "Original" in the list becomes the original language.

| Rule | Movies | Series |
|---|---|---|
| Profile language | Any: no check. Original: must include the original. A language: must include it | None |
| Preferring or refusing languages | Custom format conditions | Custom format conditions, with a negative score or a minimum score |

Alternative titles kept for a film cover the profile language and any language a positively scored format asks for.

Related release rules, movies only (Settings > Indexers): `allowHardcodedSubs` (off) with
`whitelistedHardcodedSubs` (comma-separated subtitle tags still allowed); `preferIndexerFlags` (off). Subtitle
languages are [subtitles](subtitles.md), and title and metadata languages are [movies](movies.md) and
[series](series.md).

### 3.9 Movies and series compared

| Subject | Movies (Radarr) | Series (Sonarr) |
|---|---|---|
| Qualities | 30, with pre-release, DVD-R, BR-DISK | 22 |
| Sizes | On definitions | On profile items |
| Profile language | Yes | No |
| Conditions | Edition, modifier, year | Release type |
| Indexer flags | 12 values | 9 values |
| Release profile | One indexer | Several, excluded tags, air date, season packs |
| Upgrades | One file per film | Every covered episode, season pack setting |

## 4. Data

Names as in [data-model](data-model.md) 5.3. Every list is per `media_type`.

| Table | Columns |
|---|---|
| `quality_profile` | `id`, `media_type`, `name`, `is_default`, `upgrade_allowed`, `cutoff` (item or group name), `items jsonb`, `min_format_score`, `cutoff_format_score`, `min_upgrade_format_score`, `format_items jsonb` (`[{formatId, score}]`), `language int?` (movies) |
| `quality_definition` | `id`, `media_type`, `quality`, `title`, `min_size`, `preferred_size`, `max_size` |
| `custom_format` | `id`, `media_type`, `name`, `include_when_renaming`, `specifications jsonb` (the array of 3.5, `fields` as an object, numbers in that application's enum) |
| `delay_profile` | `id`, `media_type`, `is_default`, `sort_order`, `enable_torrent`, `torrent_delay`, `bypass_if_highest_quality`, `bypass_if_above_score`, `minimum_format_score`, `tags int[]` |
| `release_profile` | `id`, `media_type`, `name`, `enabled`, `required text[]`, `ignored text[]`, `indexer_ids int[]`, `tags int[]`, `excluded_tags int[]`, `air_date_restriction`, `air_date_grace_period`, `allow_season_pack_without_all_aired` |

Items hold `{quality, allowed}` or `{id, name, allowed, items}`, with `minSize`, `preferredSize`, `maxSize` where
3.1 puts them. A cutoff naming a group or quality is turned into the source's numeric id at the API.

**Migration:** add the missing qualities to existing profiles as not allowed, in default order; give groups ids;
insert default definitions; keep existing item sizes, names and cutoffs. Existing files get languages by re-parsing
their scene or file name, else the original language. No existing decision changes.

## 5. API

Castrarium's UI API under `/api/v1` takes `?mediaType=movie|series|music|book`. Reading profiles needs sign-in;
everything else needs Admin.

| Route | Methods |
|---|---|
| `/qualityprofile`, `/qualityprofile/{id}` | GET, POST, PUT, DELETE |
| `/qualityprofile/schema` | GET a blank profile with every quality and format |
| `/customformat`, `/customformat/{id}` | GET, POST, PUT, DELETE |
| `/customformat/bulk` | PUT (`ids`, `includeCustomFormatWhenRenaming`), DELETE (`ids`) |
| `/customformat/schema` | GET |
| `/qualitydefinition`, `/{id}`, `/update`, `/limits` | GET; PUT one; PUT many; GET slider limits |
| `/qualitydefinition/reset` | POST `resetTitles` |
| `/delayprofile`, `/{id}`, `/order` | GET, POST, PUT, DELETE; PUT order |
| `/releaseprofile`, `/{id}` | GET, POST, PUT, DELETE |
| `/language` | GET |
| `/parse?title=` | Also returns languages, matched formats and, for a matched title, the score |

**Source APIs** ([api-and-urls](api-and-urls.md)): `/radarr/api/v3` and `/sonarr/api/v3`, `/sonarr/api/v5` serve the
same resources with upstream paths, fields and validation messages from each version's `openapi.json`, including
`PUT delayprofile/reorder/{id}?after=`, `qualityprofile/schema`, and the `ResetQualityDefinitions` command. Fields are
camelCase (`upgradeAllowed`, `formatItems[{format,name,score}]`, `items`, `includeCustomFormatWhenRenaming`).

- A profile write must list every format of the media type and every quality.
- `delayprofile` answers `enableUsenet: false`, `usenetDelay: 0`, `preferredProtocol: "torrent"`; those values are
  accepted and ignored on write. A write with `enableTorrent: false` on the default is a 400.
- v3 `releaseprofile` uses `indexerId` (0 all; the first of the list) and takes `required`, `ignored` as an array or
  comma-separated string. Sonarr v5 uses `indexerIds`. Stored "all" is always an empty list.
- Lidarr and Readarr shapes are in [music](music.md) and [books](books.md).

## 6. Screens

Sonarr's settings pages in the Castrarium theme, with a media type switch. See [frontend](frontend.md).

| Page | Contents and actions |
|---|---|
| `/settings/profiles` Quality | Cards (allowed qualities, cutoff marked); add, edit, clone, delete. Editor: name, language (movies), upgrades allowed, upgrade until, minimum score, upgrade until score, minimum increment, a score per format (sortable), qualities with tick boxes, drag to order, **Edit groups** to group and name; series size sliders per quality |
| `/settings/profiles` Delay | Table, drag to reorder; editor with torrent on/off, delay, both bypasses, tags |
| `/settings/profiles` Release | Cards; editor with every field of 3.7 |
| `/settings/quality` | One row per quality: title; movies also size slider and number inputs with the resulting size per hour; reset (option: titles) |
| `/settings/customformats` | Cards; add, edit, clone, delete, import, export (copy), **Manage** (select many: include when renaming, delete). Editor: conditions, add from the schema or a preset, negate and required |
| `/settings/mediamanagement` | Propers and repacks; season pack upgrade and threshold |
| `/settings/indexers` | Maximum size, hardcoded subtitles, prefer indexer flags |

A test box on the custom formats page sends a release name to `/parse` and lists what matched.

## 7. Jobs and events

No scheduled job. Default profiles and definitions are created at start-up. Changes to these lists are published so
open screens and waiting releases re-read them; pending releases are judged again before being grabbed.

## 8. Acceptance tests

1. Upstream's test cases for custom format matching, upgradable, delay, release restriction, size, language, proper
   and repack pass, under the rules of the [decision engine](decision-engine.md) 4.
2. A format with two release title conditions and a negated resolution: either title matches unless the resolution
   does; a failing `required` condition defeats a passing one of the same type.
3. A format exported by Radarr, and one by Sonarr, import unchanged and export identically. A movie-only condition
   imported for series names the condition and saves nothing.
4. Adding a format appears in every profile of its media type at 0; deleting the last one resets the three scores.
5. Below the minimum score a release is rejected with its formats and score; raising the score re-judges files.
6. Each row of 3.4 has a case, including upgrades off with a proper.
7. A 120 minute film and a season pack are accepted and rejected at the exact size limits.
8. With a 60 minute delay a release is pending; a highest quality or high score release is grabbed at once; a user
   search ignores the delay.
9. Tagged release, delay and excluded tags apply only to the right titles and indexers.
10. A movie profile set to French rejects an English release; a name with no language counts as the original.
11. A Radarr or Sonarr sync client (such as Recyclarr) reads, creates and updates formats, profiles and definitions
    through the source APIs.
12. Today's database migrates with every existing profile choosing the same releases as before.

## 9. Open decisions

One change to an agreed design: Radarr's `preferIndexerFlags` (off by default) orders releases by flag points (2 for
freeleech, double upload, internal, PTP golden or approved; 1 for halfleech). The order in
[decision engine](decision-engine.md) 7 has no such step. Recommendation: add it after indexer priority, movies only,
when the setting is on.
