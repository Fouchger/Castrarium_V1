// A movie's file records and Radarr's Manage Files: editing, deleting and
// importing the files in the movie's folder.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MediaFiles/DiskScanService.cs,
// MediaFileTableCleanupService.cs, MediaFileDeletionService.cs,
// MovieImport/Manual/ManualImportService.cs,
// MovieImport/Aggregation/Aggregators/AggregateLanguage.cs and
// src/Radarr.Api.V3/MovieFiles/MovieFileController.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediainfo"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var probeMedia = mediainfo.Probe

// movieVideos are the movie files in a folder, extras and samples left out.
func movieVideos(dir string) []movieFile {
	return slices.DeleteFunc(listMovieFiles(dir), func(f movieFile) bool { return f.Type != "movie" })
}

func relativeVideoPath(dir string, f models.MovieFile) string {
	return filepath.Join(dir, filepath.FromSlash(f.RelativePath))
}

// readMedia returns what ffprobe says of a file, or nil if it cannot be
// read: the file is still the movie's.
func readMedia(ctx context.Context, path string) *models.MediaInfo {
	// "Analyse video files".
	if !mediamanage.Current().EnableMediaInfo {
		return nil
	}
	info, err := probeMedia(ctx, path)
	if err != nil {
		applog.Warnf("MediaInfo", "unable to read %s: %v", path, err)
		return nil
	}
	return info
}

// parsedMovieFile is a record with what a name says of the file. name is the
// file's, or the release's it came from.
func parsedMovieFile(movie models.MovieLibraryEntry, originalLanguage, name string) models.MovieFile {
	tags := models.ReleaseTags(name, movie.Title)
	f := models.MovieFile{
		MovieID:      movie.ID,
		Quality:      models.ParseQuality(name),
		LanguageIDs:  models.FileLanguages(tags, originalLanguage),
		ReleaseGroup: models.ParseReleaseGroup(tags),
		Edition:      models.ParseEdition(tags),
	}
	f.Proper, f.Real = models.ParseRevision(tags)
	return f
}

// planMovieFiles compares the records with the folder: which records are
// gone, and which have moved (renamed, so of the same size) or changed size.
func planMovieFiles(records []models.MovieFile, videos []movieFile) (gone []models.MovieFile, changed []models.MovieFile, unmapped []movieFile) {
	found := map[string]movieFile{}
	for _, v := range videos {
		found[v.RelativePath] = v
	}
	claimed := map[string]bool{}
	var missing []models.MovieFile
	for _, r := range records {
		v, ok := found[r.RelativePath]
		if !ok {
			missing = append(missing, r)
			continue
		}
		claimed[v.RelativePath] = true
		if v.Size != r.Size {
			r.Size, r.MediaInfo = v.Size, nil
			changed = append(changed, r)
		} else if r.MediaInfo == nil {
			changed = append(changed, r)
		}
	}
	for _, r := range missing {
		var same []movieFile
		for _, v := range videos {
			if !claimed[v.RelativePath] && v.Size == r.Size {
				same = append(same, v)
			}
		}
		if len(same) != 1 {
			gone = append(gone, r)
			continue
		}
		claimed[same[0].RelativePath] = true
		r.RelativePath = same[0].RelativePath
		changed = append(changed, r)
	}
	for _, v := range videos {
		if !claimed[v.RelativePath] {
			unmapped = append(unmapped, v)
		}
	}
	return gone, changed, unmapped
}

// syncMovieFiles is Radarr's rescan of one folder: records of files that are
// gone are removed, changed files are read again and, when the movie has no
// recorded file, its largest video is imported. It returns what is left, the
// movie's own file first.
func syncMovieFiles(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, dir string) ([]models.MovieFile, error) {
	records, err := db.ListMovieFiles(ctx, pool, movie.ID)
	if err != nil {
		return nil, err
	}
	gone, changed, unmapped := planMovieFiles(records, movieVideos(dir))
	for _, f := range gone {
		if err := db.DeleteMovieFileRecord(ctx, pool, f.ID); err != nil {
			return nil, err
		}
	}
	for _, f := range changed {
		if f.MediaInfo == nil {
			f.MediaInfo = readMedia(ctx, relativeVideoPath(dir, f))
		}
		if err := db.SetMovieFileOnDisk(ctx, pool, f); err != nil {
			return nil, err
		}
	}
	if len(records) == len(gone) && len(unmapped) > 0 {
		main := slices.MaxFunc(unmapped, func(a, b movieFile) int { return int(a.Size - b.Size) })
		language, err := db.MovieOriginalLanguage(ctx, pool, movie.ID)
		if err != nil {
			return nil, err
		}
		f := parsedMovieFile(movie, language, filepath.Base(filepath.FromSlash(main.RelativePath)))
		f.RelativePath, f.Size = main.RelativePath, main.Size
		switch {
		// What was recorded before files had records says more than a name.
		case len(records) == 0 && movie.FileQuality != "" && movie.FileQuality != models.QualityUnknown:
			f.Quality = movie.FileQuality
		case f.Quality == models.QualityUnknown:
			f.Quality = models.ParseQuality(filepath.Base(dir))
		}
		f.MediaInfo = readMedia(ctx, relativeVideoPath(dir, f))
		if err := db.SaveMovieFile(ctx, pool, f); err != nil {
			return nil, err
		}
	}
	return db.ListMovieFiles(ctx, pool, movie.ID)
}

// applyMovieFiles makes the library entry agree with the movie's records.
func applyMovieFiles(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, files []models.MovieFile) error {
	if len(files) == 0 {
		if !movie.HasFile {
			return nil
		}
		return markMovieFileMissing(ctx, pool, movie.ID)
	}
	if !movie.HasFile {
		if err := db.MarkMovieImported(ctx, pool, movie.ID, files[0].Quality); err != nil {
			return err
		}
		plexsync.CompleteAndNotify(ctx, pool, "movie", movie.TmdbID, false)
	}
	return db.SetMovieFileSummary(ctx, pool, movie.ID, files[0].Quality, files[0].Size)
}

// applyGrab sets what the grab knew, or the user overrode, about a release.
func applyGrab(f *models.MovieFile, grab models.HistoryData) {
	if grab.ReleaseSource == "" {
		return // grabbed before this was recorded
	}
	if len(grab.LanguageIDs) > 0 {
		f.LanguageIDs = grab.LanguageIDs
	}
	f.Proper, f.Real, f.IndexerFlags = grab.Proper, grab.Real, grab.IndexerFlags
}

// recordImportedFile replaces a movie's records with the file a download was
// just imported to, named from the release rather than the renamed file.
func recordImportedFile(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, path, quality, release string, grab models.HistoryData) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	language, err := db.MovieOriginalLanguage(ctx, pool, movie.ID)
	if err != nil {
		return err
	}
	f := parsedMovieFile(movie, language, release)
	f.RelativePath, f.Size, f.Quality = filepath.Base(path), info.Size(), quality
	applyGrab(&f, grab)
	f.MediaInfo = readMedia(ctx, path)
	if err := db.DeleteMovieFileRecords(ctx, pool, movie.ID); err != nil {
		return err
	}
	if err := db.SaveMovieFile(ctx, pool, f); err != nil {
		return err
	}
	return db.SetMovieFileSummary(ctx, pool, movie.ID, f.Quality, f.Size)
}

// mainMovieFile is the path of the movie's own file in dir: its newest record
// that is there, else the largest video.
func mainMovieFile(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, dir string) string {
	records, err := db.ListMovieFiles(ctx, pool, movie.ID)
	if err != nil {
		applog.Warnf("Movies", "listing files of %q: %v", movie.Title, err)
	}
	for _, f := range records {
		if info, err := os.Stat(relativeVideoPath(dir, f)); err == nil && !info.IsDir() {
			return relativeVideoPath(dir, f)
		}
	}
	return findMovieFile(dir)
}

// movieForFiles reads the movie of the request, writing the error if it
// cannot.
func (s *Server) movieForFiles(w http.ResponseWriter, r *http.Request) (models.MovieLibraryEntry, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return models.MovieLibraryEntry{}, false
	}
	movie, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return movie, false
	}
	return movie, true
}

// movieFileRecords returns a movie's records, making them for a movie whose
// file was found before there were any.
func (s *Server) movieFileRecords(ctx context.Context, movie models.MovieLibraryEntry) ([]models.MovieFile, error) {
	records, err := db.ListMovieFiles(ctx, s.DB, movie.ID)
	if err != nil {
		return nil, err
	}
	dir := movieDir(movie)
	if len(records) == 0 && movie.HasFile && findMovieFile(dir) != "" {
		if records, err = syncMovieFiles(ctx, s.DB, movie, dir); err != nil {
			return nil, err
		}
	}
	for i := range records {
		records[i].QualityCutoffNotMet = movie.Profile.CutoffUnmet(records[i].Quality)
	}
	return records, nil
}

func (s *Server) writeMovieFiles(w http.ResponseWriter, r *http.Request, movie models.MovieLibraryEntry) {
	records, err := s.movieFileRecords(r.Context(), movie)
	if err != nil {
		applog.Warnf("Movies", "listing files of %q: %v", movie.Title, err)
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie files.")
		return
	}
	writeJSON(w, http.StatusOK, records)
}

// handleListMovieFileRecords implements GET /api/v1/movies/{id}/moviefiles.
func (s *Server) handleListMovieFileRecords(w http.ResponseWriter, r *http.Request) {
	if movie, ok := s.movieForFiles(w, r); ok {
		s.writeMovieFiles(w, r, movie)
	}
}

// movieFileEdit is the editable part of a file; nil leaves a value alone.
type movieFileEdit struct {
	Quality      *string `json:"quality"`
	Proper       *bool   `json:"proper"`
	Real         *bool   `json:"real"`
	Languages    *[]int  `json:"languages"`
	ReleaseGroup *string `json:"releaseGroup"`
	Edition      *string `json:"edition"`
	IndexerFlags *int    `json:"indexerFlags"`
}

func (e movieFileEdit) apply(f *models.MovieFile) error {
	if e.Quality != nil && !slices.Contains(models.QualityLadder, *e.Quality) {
		return fmt.Errorf("Quality must be chosen for each selected file")
	}
	if e.Languages != nil && (len(*e.Languages) == 0 || slices.ContainsFunc(*e.Languages, func(id int) bool { return !models.ValidLanguageID(id) })) {
		return fmt.Errorf("Language must be chosen for each selected file")
	}
	if e.IndexerFlags != nil && !models.ValidIndexerFlags(*e.IndexerFlags) {
		return fmt.Errorf("Invalid indexer flags.")
	}
	set(&f.Quality, e.Quality)
	set(&f.Proper, e.Proper)
	set(&f.Real, e.Real)
	set(&f.LanguageIDs, e.Languages)
	set(&f.ReleaseGroup, e.ReleaseGroup)
	set(&f.Edition, e.Edition)
	set(&f.IndexerFlags, e.IndexerFlags)
	return nil
}

// handleEditMovieFiles implements PUT /api/v1/movies/{id}/moviefiles.
func (s *Server) handleEditMovieFiles(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	var body struct {
		Files []struct {
			ID int `json:"id"`
			movieFileEdit
		} `json:"files"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Files) == 0 {
		writeError(w, http.StatusBadRequest, "A valid files is required.")
		return
	}
	ctx := r.Context()
	records, err := db.ListMovieFiles(ctx, s.DB, movie.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie files.")
		return
	}
	// Every edit is checked before any is stored.
	var edited []models.MovieFile
	for _, edit := range body.Files {
		i := slices.IndexFunc(records, func(f models.MovieFile) bool { return f.ID == edit.ID })
		if i < 0 {
			writeError(w, http.StatusNotFound, "Movie file not found.")
			return
		}
		if err := edit.apply(&records[i]); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		edited = append(edited, records[i])
	}
	for _, f := range edited {
		if err := db.UpdateMovieFile(ctx, s.DB, f); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to update the movie file.")
			return
		}
	}
	if err := applyMovieFiles(ctx, s.DB, movie, records); err != nil {
		writeError(w, http.StatusInternalServerError, "Updated, but unable to update the movie.")
		return
	}
	s.writeMovieFiles(w, r, movie)
}

// rootFolderProblem is why Radarr would touch nothing in a movie's root
// folder, or "".
func rootFolderProblem(root string) string {
	if !isDir(root) {
		return fmt.Sprintf("Movie's root folder (%s) doesn't exist.", root)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) == 0 {
		return fmt.Sprintf("Movie's root folder (%s) is empty.", root)
	}
	return ""
}

// handleDeleteMovieFiles implements DELETE /api/v1/movies/{id}/moviefiles:
// the chosen files are removed from disk.
func (s *Server) handleDeleteMovieFiles(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []int `json:"ids"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid ids is required.")
		return
	}
	ctx := r.Context()
	if movie.RootFolder != "" {
		if problem := rootFolderProblem(movie.RootFolder); problem != "" {
			writeError(w, http.StatusConflict, problem)
			return
		}
	}
	dir, err := s.ownMovieDir(ctx, movie)
	if err != nil {
		applog.Warnf("Movies", "deleting files of %q: %v", movie.Title, err)
		writeError(w, http.StatusBadRequest, "This movie's folder is not its own, so nothing was deleted.")
		return
	}
	records, err := db.ListMovieFiles(ctx, s.DB, movie.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie files.")
		return
	}
	var chosen []models.MovieFile
	for _, id := range body.IDs {
		i := slices.IndexFunc(records, func(f models.MovieFile) bool { return f.ID == id })
		if i < 0 || !within(dir, relativeVideoPath(dir, records[i])) {
			writeError(w, http.StatusNotFound, "Movie file not found.")
			return
		}
		chosen = append(chosen, records[i])
	}
	for _, f := range chosen {
		applog.Infof("Movies", "Deleting movie file %s", relativeVideoPath(dir, f))
		if err := mediamanage.Current().Delete(relativeVideoPath(dir, f)); err != nil {
			applog.Warnf("Movies", "deleting %s: %v", f.RelativePath, err)
			writeError(w, http.StatusInternalServerError, "Unable to delete movie file")
			return
		}
		recordFileDeleted(ctx, s.DB, movie.ID, f.RelativePath, f.Quality, f.Size)
		publishMovieFileDeleted(ctx, s.DB, movie, connectFile(dir, relativeVideoPath(dir, f), f.Quality, f.Size), false)
		if err := db.DeleteMovieFileRecord(ctx, s.DB, f.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "Deleted, but unable to update the movie.")
			return
		}
	}
	records, err = db.ListMovieFiles(ctx, s.DB, movie.ID)
	if err == nil {
		err = applyMovieFiles(ctx, s.DB, movie, records)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Deleted, but unable to update the movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// manualImportItem is a row of Manage Files: a recorded file, or a video in
// the folder that has no record (movieFileId 0).
type manualImportItem struct {
	RelativePath string            `json:"relativePath"`
	MovieFileID  int               `json:"movieFileId,omitempty"`
	Size         int64             `json:"size"`
	Quality      string            `json:"quality"`
	Proper       bool              `json:"proper"`
	Real         bool              `json:"real"`
	Languages    []models.Language `json:"languages"`
	ReleaseGroup string            `json:"releaseGroup"`
	IndexerFlags int               `json:"indexerFlags"`
}

// manualImportItems is Radarr's GetMediaFiles(movieId).
func manualImportItems(records []models.MovieFile, videos []movieFile) []manualImportItem {
	out := []manualImportItem{}
	mapped := map[string]bool{}
	for _, f := range records {
		mapped[f.RelativePath] = true
		out = append(out, manualImportItem{f.RelativePath, f.ID, f.Size, f.Quality, f.Proper, f.Real,
			f.Languages, f.ReleaseGroup, f.IndexerFlags})
	}
	for _, v := range videos {
		if !mapped[v.RelativePath] {
			out = append(out, manualImportItem{RelativePath: v.RelativePath, Size: v.Size,
				Quality: models.QualityUnknown, Languages: models.LanguagesByID([]int{models.LanguageUnknown})})
		}
	}
	return out
}

// handleListManualImport implements GET /api/v1/movies/{id}/manualimport. A
// folder that is not the movie's alone offers no other files.
func (s *Server) handleListManualImport(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	records, err := s.movieFileRecords(r.Context(), movie)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to load manual import items")
		return
	}
	var videos []movieFile
	if dir, err := s.ownMovieDir(r.Context(), movie); err == nil {
		videos = movieVideos(dir)
	}
	writeJSON(w, http.StatusOK, manualImportItems(records, videos))
}

// handleManualImport implements POST /api/v1/movies/{id}/manualimport:
// records files already in the movie's folder, with the chosen values. They
// are neither moved nor renamed.
func (s *Server) handleManualImport(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	var body struct {
		Files []struct {
			RelativePath string `json:"relativePath"`
			movieFileEdit
		} `json:"files"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Files) == 0 {
		writeError(w, http.StatusBadRequest, "A valid files is required.")
		return
	}
	ctx := r.Context()
	dir, err := s.ownMovieDir(ctx, movie)
	if err != nil {
		writeError(w, http.StatusBadRequest, "This movie's folder is not its own, so nothing was imported.")
		return
	}
	language, err := db.MovieOriginalLanguage(ctx, s.DB, movie.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie.")
		return
	}
	videos := movieVideos(dir)
	var imports []models.MovieFile
	for _, file := range body.Files {
		i := slices.IndexFunc(videos, func(v movieFile) bool { return v.RelativePath == file.RelativePath })
		if i < 0 {
			writeError(w, http.StatusBadRequest, "That is not a movie file in this movie's folder.")
			return
		}
		f := parsedMovieFile(movie, language, filepath.Base(filepath.FromSlash(file.RelativePath)))
		if err := file.apply(&f); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		f.RelativePath, f.Size = videos[i].RelativePath, videos[i].Size
		imports = append(imports, f)
	}
	for _, f := range imports {
		f.MediaInfo = readMedia(ctx, relativeVideoPath(dir, f))
		if err := db.SaveMovieFile(ctx, s.DB, f); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to import movie")
			return
		}
	}
	if movie.FolderPath == "" {
		err = db.SetMovieFolderPath(ctx, s.DB, movie.ID, dir)
	}
	if err == nil {
		var records []models.MovieFile
		if records, err = db.ListMovieFiles(ctx, s.DB, movie.ID); err == nil {
			err = applyMovieFiles(ctx, s.DB, movie, records)
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Imported, but unable to update the movie.")
		return
	}
	s.writeMovieFiles(w, r, movie)
}

// handleMovieFileOptions implements GET /api/v1/movies/fileoptions: what a
// file's quality, languages and indexer flags may be.
func (s *Server) handleMovieFileOptions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"qualities": models.QualityLadder, "languages": models.Languages(), "indexerFlags": models.IndexerFlags,
	})
}

// recordFileDeleted adds a deleted file to History, as Radarr does.
func recordFileDeleted(ctx context.Context, pool *pgxpool.Pool, movieID int, path, quality string, size int64) {
	if err := db.AddMovieHistory(ctx, pool, movieID, models.DownloadEventDeleted, path, quality, "", "",
		models.HistoryData{Reason: "Manual", Size: size}); err != nil {
		applog.Warnf("Movies", "recording the deletion of %s: %v", path, err)
	}
}
