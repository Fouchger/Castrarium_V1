# Jackett

- **Upstream:** https://github.com/Jackett/Jackett
- **License:** GPL-2.0, *or (at your option) any later version* (verified 2026-12-24 directly
  against upstream's own `LICENSE` file — standard FSF GPLv2 text with the "or later" clause
  intact in its "How to Apply" section, same pattern as [autobrr](../autobrr/NOTICE.md))
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** [`../LICENSES/GPL-2.0-jackett.txt`](../LICENSES/GPL-2.0-jackett.txt)
- **Why Jackett, not just Prowlarr:** Castrarium's Cardigann-compatible indexer engine (see
  [#186](https://github.com/Fouchger/Castrarium/issues/186)) targets the same per-site YAML
  definition format both projects use. Prowlarr's own `Indexers` definitions repo
  (github.com/Prowlarr/Indexers) ships with no LICENSE file at all, so Jackett — the original
  source those definitions are synced from, and explicitly GPL-2.0-or-later — is the actual
  licensed upstream any ported definition is audited and attributed against.

## Compatibility

Because Jackett's own license permits licensees to apply "any later version" of the GPL,
definitions and code ported from it may be combined into and distributed under Castrarium's
GPL-3.0. As with autobrr, don't assume this for a different GPL-2.0 project without checking the
same clause is present in its own license text.

## Upstream reference

The upstream commit and release were not recorded when the bundled definitions were ported (December 2026).
Record them for every new or updated definition.

## What's been ported

`internal/cardigann/catalog/` bundles 256 definitions from this project, each naming Jackett in the file.
The table below records the first 37 individually; it is not a complete list.

When a definition or code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and that it's licensed GPL-2.0-or-later, now distributed under GPL-3.0 per that
   clause.
2. Record the file(s) ported and the date in the table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| 2026-12-24 | `internal/cardigann/catalog/1337x.yml` | `src/Jackett.Common/Definitions/1337x.yml` | Simplified for the v1 Cardigann engine's scope (no `.Config`/`.Query` template vars, no `keywordsfilters`, no `dateparse`/`fuzzytime`) -- a working single search path, not the full upstream feature set. See #193. |
| 2026-12-27 | `internal/cardigann/catalog/0magnet.yml` | `src/Jackett.Common/Definitions/0magnet.yml` | Simplified for the v1 engine: no `.Today` fallback, upstream's separate `download: infohash:` block dropped since the row's own anchor already gives a direct magnet link. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/97d.yml` | `src/Jackett.Common/Definitions/97d.yml` | Simplified for the v1 engine: no `inputs:` block (query sent directly on the path), upstream's category/filter/sort settings dropped. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/acgrip.yml` | `src/Jackett.Common/Definitions/acgrip.yml` | Simplified for the v1 engine: no `inputs:` block (query sent directly on the path), categorymappings expanded from upstream's shorthand. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/btetree.yml` | `src/Jackett.Common/Definitions/btetree.yml` | Simplified for the v1 engine: no `inputs:`/`.Config` (configurable sort dropped), categorymappings expanded from upstream's shorthand. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/byrutor.yml` | `src/Jackett.Common/Definitions/byrutor.yml` | Simplified for the v1 engine: no `inputs:` block, no `.Today` fallback. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/catorrent.yml` | `src/Jackett.Common/Definitions/catorrent.yml` | Simplified for the v1 engine: no `inputs:`/`.Today`/`.Config` (Referer header dropped). #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/crackingpatching.yml` | `src/Jackett.Common/Definitions/crackingpatching.yml` | Simplified for the v1 engine: no `inputs:` block; category mappings trimmed to two buckets. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/ebookbay.yml` | `src/Jackett.Common/Definitions/ebookbay.yml` | Simplified for the v1 engine: no `inputs:` block, first results page only (upstream also tries pages 2-5). #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/ehentai.yml` | `src/Jackett.Common/Definitions/ehentai.yml` | Simplified for the v1 engine: no `inputs:` block, first results page only. #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/extratorrent-st.yml` | `src/Jackett.Common/Definitions/extratorrent-st.yml` | Simplified for the v1 engine: upstream's `timeago` relative-date filter dropped (unsupported, raw text passed through). #352 batch 1. |
| 2026-12-27 | `internal/cardigann/catalog/1ptbar.yml` | `src/Jackett.Common/Definitions/1ptbar.yml` | First use of `login.method: cookie` (#431): a user-pasted session-cookie string in place of credentials. Second `special.php` search path dropped, upstream's `.Categories`/`.Query.IMDBID`/`.Query.DoubanID`/`.False` template vars not in this engine's context. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/agsvpt.yml` | `src/Jackett.Common/Definitions/agsvpt.yml` | `login.method: cookie` (#431). Same simplifications as 1ptbar.yml. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/aidoruonline.yml` | `src/Jackett.Common/Definitions/aidoruonline.yml` | `login.method: cookie` (#431). Upstream's `{{ join .Categories "," }}` (unregistered function, over a template var not in this engine's context) inlined as every category id. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/baozipt.yml` | `src/Jackett.Common/Definitions/baozipt.yml` | `login.method: cookie` (#431). Same simplifications as 1ptbar.yml. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/docspedia.yml` | `src/Jackett.Common/Definitions/docspedia.yml` | `login.method: cookie` (#431), upstream's own reason: "login page has embedded Cloudflare turnstile". #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/dubhe.yml` | `src/Jackett.Common/Definitions/dubhe.yml` | `login.method: cookie` (#431). Same simplifications as 1ptbar.yml. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/learnflakes.yml` | `src/Jackett.Common/Definitions/learnflakes.yml` | `login.method: cookie` (#431). Only the first of three paginated search paths used (this engine only ever uses Paths[0]). #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/leech24.yml` | `src/Jackett.Common/Definitions/leech24.yml` | `login.method: cookie` (#431). Upstream's `keywordsfilters` (unsupported) dropped, Keywords sent as-is. #352 batch 31. |
| 2026-12-27 | `internal/cardigann/catalog/eztv.yml` | `src/Jackett.Common/Definitions/eztv.yml` | First use of `search.headers` with no login (#435): a fixed Cookie header this public tracker's search needs. Upstream's `keywordsfilters` dropped, `andmatch` rows filter dropped. #352 batch 32. |
| 2026-12-27 | `internal/cardigann/catalog/filemood.yml` | `src/Jackett.Common/Definitions/filemood.yml` | `search.headers` with no login (#435): a fixed Referer. Upstream's `inputs:` block inlined onto the path; its `infohash`-based `download:` synthesis (#437) dropped in favor of the row's own details link. #352 batch 32. |
| 2026-12-27 | `internal/cardigann/catalog/1ptbar-api.yml` | `src/Jackett.Common/Definitions/1ptbar-api.yml` | `download`/`details` fields built from `.Config.passkey` (#432): the field-text rendering pass now exposes `.Config`, not just `.Result`. GET-based API-token login, Bearer header via `search.headers`. #352 batch 33. |
| 2026-12-27 | `internal/cardigann/catalog/baozipt-api.yml` | `src/Jackett.Common/Definitions/baozipt-api.yml` | `.Config.passkey` in `download`/`details` fields (#432). Same shape as 1ptbar-api.yml. #352 batch 33. |
| 2026-12-27 | `internal/cardigann/catalog/torrent9.yml` | `src/Jackett.Common/Definitions/torrent9.yml` | First use of a top-level `download:` block -- a two-step download (#433): the real magnet link only appears on the row's own details page. #352 batch 34. |
| 2026-12-27 | `internal/cardigann/catalog/torrentdownload.yml` | `src/Jackett.Common/Definitions/torrentdownload.yml` | Two-step download (#433), same mechanism as torrent9.yml. #352 batch 34. |
| 2026-12-27 | `internal/cardigann/catalog/kinozal.yml` | `src/Jackett.Common/Definitions/kinozal.yml` | First use of `search.inputs` (#434): a GET search whose query needs more than the templated path alone. #352 batch 35. |
| 2026-12-27 | `internal/cardigann/catalog/rintor.yml` | `src/Jackett.Common/Definitions/rintor.yml` | First use of `search.paths[].method: post` (#434): `search.inputs` sent as a form-encoded body instead of a query string. #352 batch 35. |
| 2026-12-27 | `internal/cardigann/catalog/extremebits.yml` | `src/Jackett.Common/Definitions/extremebits.yml` | First use of `login.selectors: true` (#436): the login form's field names are obfuscated, so `login.inputs` keys are CSS selectors instead. #352 batch 36. |
| 2026-12-27 | `internal/cardigann/catalog/speedmasterhd.yml` | `src/Jackett.Common/Definitions/speedmasterhd.yml` | `login.selectors: true` (#436) combined with `login.selectorinputs` and `login.cookies`. #352 batch 36. |
| 2026-12-27 | `internal/cardigann/catalog/btdirectory.yml` | `src/Jackett.Common/Definitions/btdirectory.yml` | First use of a result's own `infohash` field with no download/magnet link at all (#437): a magnet URI is synthesized from the infohash. #352 batch 37. |
| 2026-12-27 | `internal/cardigann/catalog/bangumi-moe.yml` | `src/Jackett.Common/Definitions/bangumi-moe.yml` | Infohash-only magnet synthesis (#437), JSON API variant. #352 batch 37. |
| 2026-12-27 | `internal/cardigann/catalog/hdspace.yml` | `src/Jackett.Common/Definitions/hdspace.yml` | First use of `SearchWithLoginViaCfsolver` (#438): a no-form POST login that also needs to clear Cloudflare first. #352 batch 38. |
| 2026-12-27 | `internal/cardigann/catalog/hdtorrents.yml` | `src/Jackett.Common/Definitions/hdtorrents.yml` | `SearchWithLoginViaCfsolver` (#438), form-login variant, combined with `login.selectorinputs` for a scraped CSRF token. #352 batch 38. |
| 2026-12-27 | `internal/cardigann/catalog/bigfangroup.yml` | `src/Jackett.Common/Definitions/bigfangroup.yml` | First use of a non-UTF8 `encoding:` field (#441): the windows-1251 response body is transcoded to UTF-8 before parsing. #352 batch 39. |
| 2026-12-27 | `internal/cardigann/catalog/yts.yml` | `src/Jackett.Common/Definitions/yts.yml` | First use of `rows.multiple` + a `..`-prefixed parent-selector, and of a `case:`-mapped field (#442). #352 batch 40. |
| 2026-12-27 | `internal/cardigann/catalog/opensharing.yml` | `src/Jackett.Common/Definitions/opensharing.yml` | First use of the `$raw` search.inputs key (#442): a `{{ range .Categories }}` loop appended to the query unescaped. #352 batch 41. |
| 2026-12-27 | `internal/cardigann/catalog/13city.yml` | `src/Jackett.Common/Definitions/13city.yml` | #442's "challenge-based cookie login" turned out to need no new engine work at all -- it's the existing `login: method: cookie` mechanism (#431). #352 batch 42. |
