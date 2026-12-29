# Sonarr

- **Upstream:** https://github.com/Sonarr/Sonarr
- **License:** GPL-3.0 (verified 2026-12-25, `LICENSE.md` at repo root — standard FSF text, no
  filled-in copyright holder, no section 7 additional permissions/restrictions)
- **Copyright:** held collectively by the project's contributors (no single named holder in the
  license file itself)
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns.

## Upstream reference

Commit `f8e9c8e6c363f4d8a225332f772afcff858f1109` (`develop`, 2026-12-19).

## What's been ported

Each file below carries a header naming the upstream files it is based on.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| 2026-12-27 | `internal/httpapi/series_library_import_handlers.go` | `RootFolders/RootFolderService.cs`, `Tv/AddSeriesService.cs`, `Series/SeriesImportController.cs` | Unmapped folders and bulk import; TMDB replaces SkyHook/TVDB. #454 |
| 2026-12-27 | `internal/httpapi/series_library_scan.go` | `MediaFiles/DiskScanService.cs` | Library rescan and its file filters; episode name parsing is original. #454 |
| 2026-12-27 | `internal/db/series_import.go` | `Tv/EpisodeRepository.cs`, `Tv/EpisodeMonitoredService.cs` | Monitor choices. #454 |
| 2026-12-27 | `web/src/components/SeriesLibraryImport/` | `frontend/src/AddSeries/ImportSeries/`, `frontend/src/RootFolder/` | Folder list and import page, restyled with Tailwind. #454 |
| 2026-12-27 | `internal/db/series_index.go`, `internal/models/series_index.go` | `SeriesStats/SeriesStatisticsRepository.cs`, `Tags/` | Series and season statistics, tags. #474 |
| 2026-12-27 | `internal/httpapi/series_index_handlers.go` | `Series/SeriesEditorController.cs`, `Tv/SeriesService.cs`, `MediaFiles/RenameEpisodeFileService.cs` | Series editor, commands, delete and rename preview. #474 |
| 2026-12-27 | `web/src/components/SeriesLibrary/` | `frontend/src/Series/Index/`, `Series/Edit/`, `Series/Delete/`, `Series/useSeries.ts`, `Series/seriesOptionsStore.ts` | Series index, its views, filters and dialogs, restyled with Tailwind. #474 |
| 2026-12-27 | `internal/httpapi/series_details_handlers.go`, `internal/db/series_details.go` | `Series/SeriesController.cs`, `Episodes/EpisodeController.cs`, `Tv/EpisodeMonitoredService.cs`, `MediaFiles/EpisodeImport/` | Series page data, monitoring, file deletion, history, season packs. #475 |
| 2026-12-27 | `web/src/components/SeriesDetails/` | `frontend/src/Series/Details/`, `frontend/src/Episode/`, `frontend/src/InteractiveSearch/` | Series page and its dialogs, restyled with Tailwind. #475 |
| 2026-12-28 | `internal/mediainfo/`, `internal/httpapi/series_episode_file_handlers.go`, `web/src/components/SeriesDetails/EpisodeSummary.tsx` | `MediaInfo/MediaInfoFormatter.cs`, `frontend/src/Episode/Summary/` | Episode file card and media info. #490 |
| 2026-12-28 | `internal/models/quality_profile.go`, `internal/models/grab_profiles.go`, `internal/httpapi/profile_handlers.go`, `internal/db/grab_profiles.go` | `Profiles/`, `Sonarr.Api.V3/Profiles/` | Quality, delay and release profiles, per library. #533, #536 |
| 2026-12-28 | `internal/autosearch/rules.go`, `internal/autosearch/decision_episode.go`, `internal/httpapi/series_search.go` | `DecisionEngine/`, `Sonarr.Api.V3/Indexers/ReleaseController.cs` | Size, delay, release, air date and season pack rules; interactive search. #535, #536 |
| 2026-12-28 | `web/src/components/Settings/SettingsProfiles/` | `frontend/src/Settings/Profiles/` | Profiles screen and editors, restyled with Tailwind. #534, #536 |
| 2026-12-28 | `internal/naming/`, `internal/mediamanage/`, `internal/mediaimport/`, `internal/autosearch/rules.go`, `internal/httpapi/media_wiring.go`, `internal/httpapi/series_episode_import.go`, `internal/httpapi/media_management_handlers.go` | `Organizer/`, `MediaFiles/` (incl. `RecycleBinProvider.cs`, `ImportScriptService.cs`, `ExtraFiles`), `Configuration/`, `DecisionEngine/Specifications/` | Media Management settings and what applies them. #537-#540 |
| 2026-12-28 | `web/src/components/Settings/SettingsMediaManagement/` | `frontend/src/Settings/MediaManagement/`, `frontend/src/RootFolder/`, `Localization/Core/en.json` | The page, token dialog and root folders list, restyled with Tailwind. #537-#540 |
| 2026-12-28 | `internal/connect/` | `NzbDrone.Core/Notifications/` (every provider, `NotificationService.cs`, `Webhook/`, `CustomScript/`), `Localization/Core/en.json` | Settings > Connect: connections, triggers, message wording, webhook and script payloads, field labels and help. Trakt signs in with the user's own API application and Twitter by PIN, not through Servarr's relay. #541-#545 |
| 2026-12-28 | `internal/httpapi/connect_events.go`, `internal/httpapi/connect_health.go`, `internal/httpapi/connect_handlers.go` | `NotificationService.cs`, `HealthCheck/`, `Sonarr.Api.V3/Notifications/` | What publishes each event, and the API. #542, #543 |
| 2026-12-28 | `web/src/components/Settings/SettingsConnect/` | `frontend/src/Settings/Notifications/` | The page, provider picker and connection dialog, restyled with Tailwind. #542 |
| 2026-12-28 | `docs/design/theme-purple.css` | `frontend/src/Styles/Themes/themes.css` | Sonarr v5 colour tokens with neutral and accent hues changed to purple. Design asset, not yet used by the app. #729 |
| 2026-12-28 | `web/src/components/SeriesLibrary/AddSeries.tsx`, `internal/httpapi/series_handlers.go` | `frontend/src/AddSeries/AddNewSeries/`, `Tv/AddSeriesService.cs` | Add Series options and what applies them (commit f8e9c8e). #630 |
| 2026-12-28 | `internal/httpapi/series_path.go` | `Validation/Paths/SeriesPathValidator.cs`, `Validation/Paths/SeriesAncestorValidator.cs`, `MediaFiles/MediaFileDeletionService.cs` | Which folders a series may have and be deleted from. #631 |
| 2026-12-28 | `internal/httpapi/series_episode_import.go` (`coversReplacedFiles`) | `MediaFiles/EpisodeImport/Specifications/SameEpisodesImportSpecification.cs` | A file is replaced only when all its episodes are (commit f8e9c8e). #626 |
| 2026-12-28 | `internal/mediamanage/types.go` | `MediaFiles/MediaFileExtensions.cs`, `Extras/Subtitles/SubtitleFileExtensions.cs` | What an import accepts (commit f8e9c8e). #611 |
| 2026-12-28 | `internal/core/release/testdata/sonarr/` | `src/NzbDrone.Core.Test/ParserTests/` at `f8e9c8e` | Parser test cases extracted to JSON by `tools/fixtures` (#733) |
| 2026-12-28 | `internal/core/release/` (`series.go`, `sonarr_regex.go`, `quality.go`, `language.go`, `group.go`, `title.go`, `files.go`) | `Parser/` (`Parser.cs`, `ParserCommon.cs`, `QualityParser.cs`, `LanguageParser.cs`, `ReleaseGroupParser.cs`, `SceneChecker.cs`, `IsoLanguages.cs`), `Qualities/`, `Languages/Language.cs`, `MediaFiles/FileExtensions.cs`, `MediaFiles/MediaFileExtensions.cs`, `Parser/Model/ParsedEpisodeInfo.cs`, `Globalization/AdditionalDiacriticsProvider.cs` | Release parser. Expressions are copied verbatim by `tools/fixtures -regex`, at `f8e9c8e` (#753) |
| 2026-12-29 | `internal/core/decision/match.go` | `Parser/ParsingService.cs` at `f8e9c8e` | Matching order and episode mapping, rewritten in Go (#805) |
| 2026-12-29 | `internal/core/decision/` (`rule_*.go`, `order.go`) | `DecisionEngine/Specifications` at `f8e9c8e` (each file names its own) | Grab rules, rewritten in Go (#805) |
