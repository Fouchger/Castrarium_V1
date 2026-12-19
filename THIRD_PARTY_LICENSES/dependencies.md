# Third-party dependency license review (#41)

A first-pass manual review of Castrarium's own direct runtime dependencies (the libraries its
built binary and frontend bundle actually link against/include) -- distinct from the ported-code
ledger in this directory's per-project folders, which covers application logic translated from
an upstream project, not a library Castrarium merely calls.

**Status: first pass, manual.** Every entry below was checked against that project's own
published license file/declaration as of this review (2026-12-16). This is not yet backed by
automated tooling (`go-licenses`, an npm license-checker) that would catch a license change on
dependency bump, or a transitive dependency this manual pass missed -- adding that tooling to CI
is a tracked follow-up (see #41's own acceptance criteria), not done yet. Do not treat this file
as a substitute for that before an actual public release.

## Go (binary dependencies -- see `go.mod`'s top `require` block; everything else in `go.sum` is
either a transitive dependency of these or a test-only dependency of one of them, not linked into
`cmd/castrarium`'s built binary)

| Module | License | Compatible with GPL-3.0 distribution? |
|---|---|---|
| `github.com/google/uuid` | BSD-3-Clause | Yes -- permissive |
| `github.com/jackc/pgx/v5` (+ `pgpassfile`, `pgservicefile`, `puddle/v2`, all same author/org) | MIT | Yes -- permissive |
| `github.com/redis/go-redis/v9` | BSD-2-Clause | Yes -- permissive |
| `golang.org/x/crypto`, `golang.org/x/sync`, `golang.org/x/sys`, `golang.org/x/text` | BSD-3-Clause | Yes -- permissive |
| `github.com/cespare/xxhash/v2` (transitive, via go-redis) | MIT | Yes -- permissive |
| `go.uber.org/atomic` (transitive, via go-redis) | MIT | Yes -- permissive |
| `github.com/PuerkitoBio/goquery` (HTML/CSS-selector parsing, `internal/indexers/definition`) | BSD-3-Clause | Yes -- permissive |
| `github.com/andybalholm/cascadia` (transitive, via goquery) | BSD-2-Clause | Yes -- permissive |
| `golang.org/x/net/html` (transitive, via goquery) | BSD-3-Clause | Yes -- permissive |
| `go.yaml.in/yaml/v3` (indexer definition parsing, `internal/indexers/definition`) | Apache-2.0 | Yes -- permissive |

## npm (frontend runtime dependencies -- see `web/package.json`'s `dependencies`, not
`devDependencies`; only these are bundled into the shipped JS, since Vite's build only includes
what the app actually imports, not the build tooling itself)

| Package | License | Compatible with GPL-3.0 distribution? |
|---|---|---|
| `react`, `react-dom` | MIT | Yes -- permissive |
| `react-router-dom` | MIT | Yes -- permissive |
| `react-intl` (#312's i18n framework, matching Seerr's own choice) | BSD-3-Clause | Yes -- permissive |
| `intl-messageformat` (transitive, via react-intl) | BSD-3-Clause | Yes -- permissive |
| `@formatjs/icu-messageformat-parser`, `@formatjs/icu-skeleton-parser`, `@formatjs/fast-memoize`, `@formatjs/intl` (transitive, via react-intl) | MIT | Yes -- permissive |
| `react-markdown` (#334's Markdown rendering decision, restricted to a small element allowlist) + its full `unified`/`remark`/`mdast`/`hast` transitive ecosystem (`remark-parse`, `remark-rehype`, `mdast-util-to-hast`, `hast-util-to-jsx-runtime`, `unist-util-visit`, `vfile`, `devlop`, `html-url-attributes`, etc.) | MIT (every package checked individually via its own `package.json` `license` field, not assumed from the ecosystem's reputation -- confirmed 91 of the install's packages are MIT, the rest are pre-existing/build-tooling-only, e.g. Vite's own `lightningcss` dependency, MPL-2.0, never bundled into shipped JS) | Yes -- permissive |

## Conclusion

Every direct runtime dependency checked is permissively licensed (MIT/BSD-2/BSD-3) and
compatible with distributing Castrarium itself under GPL-3.0 -- none of them impose a copyleft
obligation on Castrarium's own code, and their own obligations (reproducing their copyright
notice) are satisfied by this file plus each project's inclusion in a built image's bundled
license material (tracked alongside the image's own SBOM, generated in CI -- see
`.github/workflows/ci.yml`). No blocking issue found in this pass; the open item is the
automated-tooling follow-up noted above, not a licensing conflict.
