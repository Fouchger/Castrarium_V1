# Radarr

- **Upstream:** https://github.com/Radarr/Radarr
- **License:** GPL-3.0 (verified 2026-12-25, `LICENSE` at repo root — standard FSF text, no
  filled-in copyright holder, no section 7 additional permissions/restrictions)
- **Copyright:** held collectively by the project's contributors
- **Local copy of license text:** this repo's own [`LICENSE`](../../LICENSE) (identical GPL-3.0
  text) satisfies the "give recipients a copy of this License" requirement
- **Note:** upstream also has a `CLA.md` — that governs *contributing to* Radarr itself, and has
  no bearing on porting their already-published GPL-3.0 code into Castrarium.

## Compatibility

Direct GPL-3.0 -> GPL-3.0, no compatibility concerns.

## Upstream reference

Commit `720d80b20953406f8c71c3b62564606d6f52092c` (`develop`, 2026-12-25).

## What's been ported

When code is ported or closely translated from this project:

1. Add a header comment in the affected file naming this project, the specific upstream file(s)
   it's based on, and this license.
2. Record the file(s) ported and the date in a table below.

| Date | Castrarium file(s) | Upstream source | Notes |
|---|---|---|---|
| 2026-12-27 | `internal/httpapi/library_import_handlers.go`, `internal/httpapi/library_import_parse.go` | `RootFolderService.cs`, `DiskScanService.cs`, `AddMovieService.cs`, `MovieImportController.cs`, `SkyHookProxy.cs` | Library Import backend (#452), translated to Go; metadata comes from TMDB directly |
| 2026-12-27 | `web/src/components/MovieLibraryImport/` | `frontend/src/AddMovie/ImportMovie/`, `frontend/src/RootFolder/`, `importMovieActions.js` | Library Import page (#452), rewritten in TypeScript and Tailwind |
| 2026-12-27 | `internal/httpapi/movie_disk_scan.go`, `internal/autosearch/availability.go`, `internal/httpapi/movie_collections_sync.go` | `DiskScanService.cs`, `MediaFileTableCleanupService.cs`, `Movie.cs` (IsAvailable), `RefreshCollectionService.cs` | Disk scan, minimum availability and monitored collections (#456, #462) |
| 2026-12-27 | `web/src/components/MovieLibrary/` | `frontend/src/Movie/Index/`, `frontend/src/Movie/Edit/`, `frontend/src/Movie/Delete/`, `movieActions.js`, `movieIndexActions.js`, `getProgressBarKind.ts`, `MovieDetailsLinks.tsx`, `AddNewMovieModalContent.tsx` | Movie index page (#477), rewritten in TypeScript and Tailwind |
| 2026-12-27 | `internal/httpapi/movie_index_handlers.go`, `internal/db/movie_index.go` | `Movie.cs`, `SkyHookProxy.cs`, `MovieEditorController.cs` | Movie index backend (#477), translated to Go; metadata comes from TMDB directly |
| 2026-12-27 | `web/src/components/LibraryMovie/` | `frontend/src/Movie/Details/`, `frontend/src/Movie/History/`, `frontend/src/InteractiveSearch/`, `frontend/src/MovieFile/` | Movie details page and its dialogs (#477), rewritten in TypeScript and Tailwind |
| 2026-12-27 | `internal/httpapi/movie_details_handlers.go`, `internal/db/movie_details.go` | `Movie.cs`, `MovieFileController.cs`, `ExtraFileController.cs`, `HistoryController.cs` | Movie page backend (#477), translated to Go |
| 2026-12-28 | `internal/models/language.go`, `internal/models/release.go` | `Language.cs`, `IsoLanguages.cs`, `LanguageParser.cs`, `ReleaseGroupParser.cs`, `ParserCommon.cs`, `Parser.cs` (edition), `QualityParser.cs` (revision), `IndexerFlags.cs` | File name parsing (#496), translated to Go; lookarounds rewritten for RE2 |
| 2026-12-28 | `internal/mediainfo/`, `internal/httpapi/movie_files.go`, `internal/httpapi/movie_index_handlers.go` (commands) | `VideoFileInfoReader.cs`, `MediaInfoFormatter.cs`, `MediaInfoResource.cs`, `DiskScanService.cs`, `MediaFileTableCleanupService.cs`, `MediaFileDeletionService.cs`, `ManualImportService.cs`, `AggregateLanguage.cs`, `MovieFileController.cs`, `RefreshMovieService.cs` | Movie file records, Manage Files and Refresh & Scan (#492, #496) |
| 2026-12-28 | `web/src/components/LibraryMovie/` | `frontend/src/MovieFile/`, `frontend/src/InteractiveImport/`, `formatBitrate.ts` | Files table, Edit Movie File, media info and Manage Files (#496) |
| 2026-12-28 | `internal/autosearch/decision.go`, `internal/autosearch/movie.go`, `internal/indexers/movie.go`, `internal/httpapi/movie_search.go` | `DownloadDecisionMaker.cs`, `DownloadDecisionComparer.cs`, `DecisionEngine/Specifications/`, `UpgradableSpecification.cs`, `MoviesSearchService.cs`, `NewznabRequestGenerator.cs`, `ReleaseController.cs`, `ReleaseResource.cs`, `HistoryController.cs`, `HistoryService.cs`, `FailedDownloadService.cs`, `RedownloadFailedDownloadService.cs` | Search Movie, Interactive Search, History and Mark as Failed (#493, #494, #497), translated to Go; custom formats, size limits and language/delay/release profiles not ported |
| 2026-12-28 | `web/src/components/LibraryMovie/InteractiveSearch.tsx`, `web/src/components/LibraryMovie/History.tsx` | `frontend/src/InteractiveSearch/` (incl. `OverrideMatch/`, `Peers.tsx`), `releaseActions.js`, `frontend/src/Movie/History/`, `frontend/src/Activity/History/Details/` | Their dialogs (#494, #497) |
| 2026-12-28 | `internal/httpapi/movie_rename.go`, `internal/httpapi/movie_path.go`, `web/src/components/LibraryMovie/PreviewRename.tsx`, `web/src/components/MovieLibrary/EditMovie.tsx` | `RenameMovieFileService.cs`, `RenameMovieController.cs`, `RootFolderValidator.cs`, `MoviePathValidation.cs`, `MovieAncestorValidator.cs`, `MoveMovieService.cs`, `frontend/src/Organize/`, `frontend/src/Movie/Edit/`, `frontend/src/Movie/MoveMovie/`, `frontend/src/Components/FileBrowser/` | Preview Rename and Edit Movie (#495, #498) |

Comparing duplicate copies in Library Import (`internal/httpapi/movie_copies.go`,
`web/src/components/MovieLibraryImport/Duplicates.tsx`) is Castrarium's own;
Radarr has no equivalent.
| 2026-12-28 | `internal/httpapi/collections_handlers.go`, `internal/httpapi/movie_collections_sync.go`, `internal/db/movie_collection.go` | `CollectionController.cs`, `RefreshCollectionService.cs`, `AddMovieCollectionService.cs`, `MovieCollectionService.cs` | Stored collections, refresh and collection editing (#501) |
| 2026-12-28 | `web/src/components/MovieCollections/` | `frontend/src/Collection/` (`Collection.js`, `CollectionFooter.tsx`, `Menus/`, `Overview/`, `Edit/`, `AddNewMovieCollectionMovieModalContent.tsx`), `movieCollectionActions.js` | Collections page, its dialogs and bulk editing (#502-#506) |
| 2026-12-28 | `internal/autosearch/decision.go`, `internal/autosearch/movie.go` | `DecisionEngine/Specifications/AcceptableSizeSpecification.cs` | Size limits by movie runtime, 110 minutes when unknown. #535 |
| 2026-12-28 | `internal/naming/`, `internal/mediamanage/`, `web/src/components/Settings/SettingsMediaManagement/` | `Organizer/FileNameBuilder.cs`, `MediaFiles/`, `frontend/src/Settings/MediaManagement/` | Movie naming and file handling options on Settings > Media Management. #537-#540 |
| 2026-12-28 | `internal/connect/`, `internal/httpapi/connect_events.go` | `NzbDrone.Core/Notifications/` (`Pushsafer/`, movie events) | Movie triggers and the Pushsafer connection. #541-#545 |
| 2026-12-28 | `internal/core/release/testdata/radarr/` | `src/NzbDrone.Core.Test/ParserTests/` at `1652275` | Parser test cases extracted to JSON by `tools/fixtures` (#733) |
| 2026-12-28 | `internal/core/release/` (`movie.go`, `radarr_regex.go`, `quality.go`, `language.go`, `group.go`, `title.go`, `files.go`) | `Parser/` (`Parser.cs`, `ParserCommon.cs`, `QualityParser.cs`, `LanguageParser.cs`, `ReleaseGroupParser.cs`, `SceneChecker.cs`, `IsoLanguages.cs`), `Qualities/`, `Languages/Language.cs`, `MediaFiles/FileExtensions.cs`, `MediaFiles/MediaFileExtensions.cs` | Release parser. Expressions are copied verbatim by `tools/fixtures -regex`, at `1652275` (#753) |
| 2026-12-28 | `internal/mediamanage/types.go` | `MediaFiles/MediaFileExtensions.cs` at `1652275` | `.mk3d` among the video extensions (#611) |
| 2026-12-29 | `internal/backup/`, `internal/httpapi/backup_handlers.go`, `cmd/server/backup.go` | `NzbDrone.Core/Backup/BackupService.cs`, `Radarr.Api.V3/System/Backup/BackupController.cs` at `1652275` | Backup kinds, schedule, retention, restore and the `/system/backup` routes (#718), written in Go for PostgreSQL |
| 2026-12-29 | `internal/core/decision/match.go` | `Parser/ParsingService.cs` at `1652275` | Movie title and year matching, rewritten in Go (#805) |
| 2026-12-29 | `internal/core/decision/rule_hardcoded_subs.go` | `DecisionEngine/Specifications/HardcodeSubsSpecification.cs` at `1652275` | Rewritten in Go (#805) |
