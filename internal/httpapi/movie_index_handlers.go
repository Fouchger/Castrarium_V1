package httpapi

// The back end of Radarr's Movie index (issue #477): its commands, movie
// editor, delete options and rename preview.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Movies/Movie.cs, MetadataSource/SkyHook/SkyHookProxy.cs,
// Radarr.Api.V3/Movies/MovieEditorController.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// movieRssSyncJobID is the job "RSS Sync" runs: Castrarium's periodic search
// for wanted movies.
const movieRssSyncJobID = "movie-auto-search"

// movieDir is the movie's own folder.
func movieDir(m models.MovieLibraryEntry) string {
	if m.FolderPath != "" {
		return m.FolderPath
	}
	return mediaimport.MovieFolder(m.RootFolder, naming.Movie{Title: m.Title, Year: m.Year, TmdbID: m.TmdbID, Version: m.Version})
}

// movieStatus is Radarr's release status, from TMDB's dates.
func movieStatus(cinema, digital, physical string, now time.Time) string {
	today := now.Format("2006-01-02")
	passed := func(d string) bool { return d != "" && d <= today }
	switch {
	case passed(digital) || passed(physical):
		return "released"
	case !passed(cinema):
		return "announced"
	case digital == "" && physical == "" && cinema < now.AddDate(0, 0, -90).Format("2006-01-02"):
		return "released"
	}
	return "inCinemas"
}

// movieReleaseDate is Radarr's Movie.GetReleaseDate.
func movieReleaseDate(minimum, cinema, digital, physical string) string {
	earliest := func(dates ...string) string {
		best := ""
		for _, d := range dates {
			if d != "" && (best == "" || d < best) {
				best = d
			}
		}
		return best
	}
	switch {
	case minimum == "announced":
		return earliest(cinema, digital, physical)
	case minimum == "inCinemas" && cinema != "":
		return cinema
	case digital != "" || physical != "":
		return earliest(digital, physical)
	}
	if t, err := time.Parse("2006-01-02", cinema); err == nil {
		return t.AddDate(0, 0, 90).Format("2006-01-02")
	}
	return ""
}

// queuedMovies is the set of movies with a release still downloading.
func (s *Server) queuedMovies(ctx context.Context) map[int]bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return nil
	}
	torrents, err := client.ListTorrents(ctx, radarrDownloadCategory)
	if err != nil || len(torrents) == 0 {
		return nil
	}
	hashes, err := db.ListGrabbedMovieHashes(ctx, s.DB)
	if err != nil {
		return nil
	}
	out := map[int]bool{}
	for _, t := range torrents {
		if id, ok := hashes[strings.ToLower(t.Hash)]; ok && t.Progress < 1 {
			out[id] = true
		}
	}
	return out
}

// movieIndex is the library with what is worked out rather than stored.
func (s *Server) movieIndex(ctx context.Context) ([]models.MovieIndexItem, error) {
	items, err := db.ListMovieIndex(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	queued := s.queuedMovies(ctx)
	now := time.Now()
	for i := range items {
		m := &items[i]
		m.Path = movieDir(m.MovieLibraryEntry)
		m.Status = movieStatus(m.InCinemas, m.DigitalRelease, m.PhysicalRelease, now)
		m.ReleaseDate = movieReleaseDate(m.MinimumAvailability, m.InCinemas, m.DigitalRelease, m.PhysicalRelease)
		m.IsAvailable = autosearch.IsAvailable(m.MinimumAvailability, m.InCinemas, m.DigitalRelease, m.PhysicalRelease, now)
		m.Queued = queued[m.ID]
	}
	return items, nil
}

// handleListMovieLibrary implements GET /api/v1/movies: the Movies index.
func (s *Server) handleListMovieLibrary(w http.ResponseWriter, r *http.Request) {
	items, err := s.movieIndex(r.Context())
	if err != nil {
		applog.Warnf("Movies", "listing the library: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// movieMetadata maps TMDB's details onto what the index shows.
func movieMetadata(d tmdb.MovieDetails) models.MovieMetadata {
	m := models.MovieMetadata{
		PosterPath: d.PosterPath, OriginalTitle: d.OriginalTitle, Overview: d.Overview,
		Certification: d.Certification, OriginalLanguage: d.OriginalLanguage, Runtime: d.Runtime,
		Popularity: d.Popularity, TmdbRating: d.VoteAverage, TmdbVotes: d.VoteCount,
		// The cinema date availability searches use (autosearch.wantedUnasked).
		InCinemas: dateOnly(d.TheatricalDate), DigitalRelease: dateOnly(d.DigitalDate),
		PhysicalRelease: dateOnly(d.PhysicalDate), ImdbID: d.ImdbID, YoutubeTrailerID: d.TrailerKey,
	}
	if m.InCinemas == "" {
		m.InCinemas = dateOnly(d.ReleaseDate)
	}
	if len(d.ProductionCompanies) > 0 {
		m.Studio = d.ProductionCompanies[0].Name
	}
	for _, g := range d.Genres {
		m.Genres = append(m.Genres, g.Name)
	}
	for _, k := range d.Keywords {
		m.Keywords = append(m.Keywords, k.Name)
	}
	if d.Collection != nil {
		m.CollectionTmdbID, m.CollectionTitle = d.Collection.ID, d.Collection.Name
	}
	return m
}

// refreshMovie re-reads a movie from TMDB.
func refreshMovie(ctx context.Context, pool *pgxpool.Pool, id, tmdbID int) error {
	details, err := tmdb.GetMovieDetails(tmdbID)
	if err == nil {
		err = db.SetMovieMetadata(ctx, pool, id, movieMetadata(details))
	}
	if err != nil {
		applog.Warnf("Movies", "refreshing movie %d: %v", id, err)
	}
	return err
}

// refreshAndScanMovie is Radarr's RefreshMovie: metadata, then the disk. It
// reports each step to progress, and returns why the disk was left unscanned
// (warning) or what failed, in Radarr's words.
func refreshAndScanMovie(ctx context.Context, pool *pgxpool.Pool, movie models.MovieLibraryEntry, manual bool, progress func(string)) (warning string, failed error) {
	progress("Updating info for " + movie.Title)
	if err := refreshMovie(ctx, pool, movie.ID, movie.TmdbID); err != nil {
		if strings.HasSuffix(err.Error(), "status 404") {
			return "", fmt.Errorf("Movie '%s' (TMDb %d) was not found, it may have been removed from The Movie Database.", movie.Title, movie.TmdbID)
		}
		failed = fmt.Errorf("Couldn't refresh info for %s", movie.Title)
	}
	if movie.RootFolder != "" && !isDir(movieDir(movie)) {
		if warning = rootFolderProblem(movie.RootFolder); warning != "" {
			return warning, failed
		}
	}
	// "Rescan Movie Folder after Refresh".
	if rescan := mediamanage.Current().RescanAfterRefresh; rescan == "never" || rescan == "afterManual" && !manual {
		return "", failed
	}
	progress("Scanning disk for " + movie.Title)
	var result diskScanResult
	if err := scanMovie(ctx, pool, movie, &result); err != nil {
		applog.Warnf("DiskScan", "scanning %q: %v", movie.Title, err)
		failed = errors.Join(failed, fmt.Errorf("Couldn't rescan movie %s", movie.Title))
	}
	return "", failed
}

// RefreshMovies is Radarr's scheduled Refresh Movie: every movie, or only
// those whose metadata was never read.
func RefreshMovies(ctx context.Context, pool *pgxpool.Pool, unrefreshedOnly bool) {
	movies, err := db.ListMovieLibrary(ctx, pool)
	if err != nil {
		applog.Warnf("Movies", "listing movies to refresh: %v", err)
		return
	}
	only := map[int]bool{}
	if unrefreshedOnly {
		ids, err := db.ListUnrefreshedMovieIDs(ctx, pool)
		if err != nil {
			applog.Warnf("Movies", "listing movies to refresh: %v", err)
			return
		}
		for _, id := range ids {
			only[id] = true
		}
	}
	for _, m := range movies {
		if !unrefreshedOnly || only[m.ID] {
			// Failures are logged where they happen.
			_, _ = refreshAndScanMovie(ctx, pool, m, false, func(string) {})
		}
	}
}

// movieCommand is a command run for the Movies pages, as Radarr reports one.
type movieCommand struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	MovieIDs []int  `json:"movieIds"`
	// Status is "started", "completed" or "failed".
	Status  string `json:"status"`
	Message string `json:"message"`
	ended   time.Time
}

// commandKept is how long a finished command's result can still be read.
const commandKept = 5 * time.Minute

var movieCommands = struct {
	sync.Mutex
	next int
	list []*movieCommand
}{}

// runMovieCommand runs a command in the background and returns its id. run
// reports progress and returns the message to finish with.
func runMovieCommand(name string, movieIDs []int, run func(context.Context, func(string)) (string, error)) int {
	movieCommands.Lock()
	movieCommands.next++
	command := &movieCommand{ID: movieCommands.next, Name: name, MovieIDs: movieIDs, Status: "started"}
	movieCommands.list = append(slices.DeleteFunc(movieCommands.list, func(c *movieCommand) bool {
		return c.Status != "started" && time.Since(c.ended) > commandKept
	}), command)
	movieCommands.Unlock()

	update := func(apply func()) {
		movieCommands.Lock()
		defer movieCommands.Unlock()
		apply()
	}
	go func() {
		message, err := "", error(nil)
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Movies", "%s: recovered from panic: %v", name, r)
				err = errors.New("Failed")
			}
			update(func() {
				command.Status, command.Message, command.ended = "completed", message, time.Now()
				if err != nil {
					command.Status, command.Message = "failed", strings.TrimSpace(err.Error()+" "+message)
				} else if message == "" {
					command.Message = "Completed"
				}
			})
		}()
		message, err = run(context.Background(), func(step string) { update(func() { command.Message = step }) })
	}()
	return command.ID
}

// movieCommandList copies the commands still known.
func movieCommandList() []movieCommand {
	movieCommands.Lock()
	defer movieCommands.Unlock()
	out := []movieCommand{}
	for _, c := range movieCommands.list {
		out = append(out, *c)
	}
	return out
}

// handleListMovieCommands implements GET /api/v1/movies/commands, what the
// toolbar spins on.
func (s *Server) handleListMovieCommands(w http.ResponseWriter, _ *http.Request) {
	running := []string{}
	for _, c := range movieCommandList() {
		if c.Status == "started" && !slices.Contains(running, c.Name) {
			running = append(running, c.Name)
		}
	}
	if job := jobs.ByID(movieRssSyncJobID); job != nil && job.Status().Running {
		running = append(running, "RssSync")
	}
	writeJSON(w, http.StatusOK, running)
}

// handleMovieCommandStatus implements GET /api/v1/movies/commands/status:
// each recent command with its movies, progress and result.
func (s *Server) handleMovieCommandStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, movieCommandList())
}

func (s *Server) moviesByIDs(ctx context.Context, ids []int) ([]models.MovieLibraryEntry, error) {
	out := make([]models.MovieLibraryEntry, 0, len(ids))
	for _, id := range ids {
		movie, err := db.GetMovieLibraryEntry(ctx, s.DB, id)
		if err != nil {
			return nil, fmt.Errorf("movie %d: %w", id, err)
		}
		out = append(out, movie)
	}
	return out, nil
}

// handleMovieCommand implements POST /api/v1/movies/commands: Radarr's
// RefreshMovie, MoviesSearch, RenameFiles, RssSync, DeleteMovieFiles
// and RefreshCollections.
func (s *Server) handleMovieCommand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		MovieIDs []int  `json:"movieIds"`
		// CollectionIDs limits RefreshCollections; none means all.
		CollectionIDs []int `json:"collectionIds"`
		// Files are the movie file ids RenameFiles renames.
		Files []int `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if body.Name == "RssSync" {
		job := jobs.ByID(movieRssSyncJobID)
		if job == nil {
			writeError(w, http.StatusServiceUnavailable, "The search job is not running.")
			return
		}
		job.RunNow()
		w.WriteHeader(http.StatusAccepted)
		return
	}

	if body.Name == refreshCollectionsName {
		writeJSON(w, http.StatusAccepted, map[string]int{"id": startCollectionRefresh(s.DB, body.CollectionIDs, true)})
		return
	}

	library, err := s.moviesByIDs(r.Context(), body.MovieIDs)
	if err != nil || len(library) == 0 {
		writeError(w, http.StatusBadRequest, "A valid movieIds is required.")
		return
	}
	switch body.Name {
	case "RefreshMovie":
		id := runMovieCommand(body.Name, body.MovieIDs, func(ctx context.Context, progress func(string)) (string, error) {
			var messages []string
			var failed error
			for _, movie := range library {
				warning, err := refreshAndScanMovie(ctx, s.DB, movie, true, progress)
				if warning != "" {
					messages = append(messages, warning)
				}
				if err != nil {
					failed = errors.Join(failed, err)
				}
			}
			return strings.Join(messages, " "), failed
		})
		writeJSON(w, http.StatusAccepted, map[string]int{"id": id})
		return
	case "RenameFiles":
		if len(library) != 1 || len(body.Files) == 0 {
			writeError(w, http.StatusBadRequest, "One movie and the files to rename are required.")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]int{"id": s.renameFilesCommand(library[0], body.Files)})
		return
	case "MoviesSearch":
		writeJSON(w, http.StatusAccepted, map[string]int{"id": s.searchMovies(library, true)})
		return
	case "DeleteMovieFiles":
		runMovieCommand(body.Name, body.MovieIDs, func(ctx context.Context, _ func(string)) (string, error) {
			var failed error
			for _, movie := range library {
				if err := s.deleteMovieFiles(ctx, movie); err != nil {
					applog.Warnf("Movies", "deleting files of %q: %v", movie.Title, err)
					failed = errors.Join(failed, fmt.Errorf("Unable to delete the files of %s", movie.Title))
				}
			}
			return "", failed
		})
	default:
		writeError(w, http.StatusBadRequest, "Unknown command.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// within reports whether path is dir or inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ownMovieDir returns the movie's folder, or an error if deleting inside it
// could take anything else: it must be inside a root folder, hold no root
// folder and be shared with no other movie or series.
func (s *Server) ownMovieDir(ctx context.Context, movie models.MovieLibraryEntry) (string, error) {
	dir := movieDir(movie)
	if movie.RootFolder == "" && movie.FolderPath == "" || !s.insideRootFolder(ctx, dir) {
		return "", fmt.Errorf("%s is not inside a root folder", dir)
	}
	roots, err := db.ListRootFolders(ctx, s.DB)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		if within(dir, root.Path) {
			return "", fmt.Errorf("%s holds a root folder", dir)
		}
	}
	movies, err := db.ListMovieLibrary(ctx, s.DB)
	if err != nil {
		return "", err
	}
	for _, other := range movies {
		if other.ID != movie.ID && (within(dir, movieDir(other)) || within(movieDir(other), dir)) {
			return "", fmt.Errorf("%s is shared with %q", dir, other.Title)
		}
	}
	shows, err := db.ListSeriesLibrary(ctx, s.DB)
	if err != nil {
		return "", err
	}
	for _, show := range shows {
		if within(dir, seriesDir(show)) || within(seriesDir(show), dir) {
			return "", fmt.Errorf("%s is shared with %q", dir, show.Title)
		}
	}
	return dir, nil
}

// deleteMovieFiles removes a movie's video files, keeping its folder and
// extras.
func (s *Server) deleteMovieFiles(ctx context.Context, movie models.MovieLibraryEntry) error {
	dir, err := s.ownMovieDir(ctx, movie)
	if err != nil {
		return err
	}
	for file := findMovieFile(dir); file != ""; file = findMovieFile(dir) {
		info, statErr := os.Stat(file)
		if err := mediamanage.Current().Delete(file); err != nil {
			return err
		}
		if statErr == nil {
			name := filepath.Base(file)
			recordFileDeleted(ctx, s.DB, movie.ID, name, models.ParseQuality(name), info.Size())
			publishMovieFileDeleted(ctx, s.DB, movie, connectFile(dir, file, models.ParseQuality(name), info.Size()), false)
		}
	}
	if movie.HasFile && isDir(dir) {
		mediamanage.Current().RemoveEmptyFolders(dir, true)
		return markMovieFileMissing(ctx, s.DB, movie.ID)
	}
	return nil
}

// errSharedFolder is why nothing in a folder that is not the movie's alone is
// deleted, moved or renamed.
var errSharedFolder = errors.New("This movie's folder is not its own")

// deleteMovie removes a movie from the library and, if asked, its folder.
func (s *Server) deleteMovie(ctx context.Context, id int, deleteFiles, addExclusion bool) error {
	movie, err := db.GetMovieLibraryEntry(ctx, s.DB, id)
	if err != nil {
		return err
	}
	if deleteFiles {
		dir, err := s.ownMovieDir(ctx, movie)
		if err != nil {
			return fmt.Errorf("%w: %v", errSharedFolder, err)
		}
		if err := mediamanage.Current().Delete(dir); err != nil {
			return err
		}
		if movie.HasFile {
			if err := db.MarkMovieFileMissing(ctx, s.DB, movie.ID); err != nil {
				return err
			}
		}
	}
	if addExclusion {
		if err := db.AddImportExclusion(ctx, s.DB, movie.TmdbID, movie.Title); err != nil {
			return err
		}
	}
	media := connectMovie(ctx, s.DB, movie)
	if err := db.RemoveMovieFromLibrary(ctx, s.DB, id); err != nil {
		return err
	}
	publishMovieDeleted(media, s.DB, deleteFiles)
	return nil
}

// handleRemoveMovie implements DELETE
// /api/v1/movies/{id}?deleteFiles=true&addImportExclusion=true.
func (s *Server) handleRemoveMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	q := r.URL.Query()
	if err := s.deleteMovie(r.Context(), id, q.Get("deleteFiles") == "true", q.Get("addImportExclusion") == "true"); err != nil {
		applog.Warnf("Movies", "deleting movie %d: %v", id, err)
		writeDeleteError(w, err, "Unable to remove this movie.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteMoviesBulk implements DELETE /api/v1/movies/editor.
func (s *Server) handleDeleteMoviesBulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MovieIDs           []int `json:"movieIds"`
		DeleteFiles        bool  `json:"deleteFiles"`
		AddImportExclusion bool  `json:"addImportExclusion"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.MovieIDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid movieIds is required.")
		return
	}
	for _, id := range body.MovieIDs {
		if err := s.deleteMovie(r.Context(), id, body.DeleteFiles, body.AddImportExclusion); err != nil {
			applog.Warnf("Movies", "deleting movie %d: %v", id, err)
			writeDeleteError(w, err, "Unable to delete every selected movie.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeDeleteError(w http.ResponseWriter, err error, otherwise string) {
	if errors.Is(err, errSharedFolder) {
		writeError(w, http.StatusBadRequest, errSharedFolder.Error()+", so it was not deleted. Untick Delete Movie Files to remove it from the library only.")
		return
	}
	writeError(w, http.StatusInternalServerError, otherwise)
}

type movieEditorBody struct {
	MovieIDs            []int   `json:"movieIds"`
	Monitored           *bool   `json:"monitored"`
	QualityProfileID    *int    `json:"qualityProfileId"`
	MinimumAvailability *string `json:"minimumAvailability"`
	RootFolder          *string `json:"rootFolderPath"`
	Path                *string `json:"path"`
	MoveFiles           bool    `json:"moveFiles"`
	Tags                []int   `json:"tags"`
	ApplyTags           string  `json:"applyTags"`
}

func (b movieEditorBody) valid(ctx context.Context, pool *pgxpool.Pool) error {
	if len(b.MovieIDs) == 0 {
		return fmt.Errorf("A valid movieIds is required.")
	}
	if b.MinimumAvailability != nil && !minimumAvailabilities[*b.MinimumAvailability] {
		return fmt.Errorf("Invalid minimumAvailability.")
	}
	if b.ApplyTags != "" && !slices.Contains([]string{"add", "remove", "replace"}, b.ApplyTags) {
		return fmt.Errorf("Invalid applyTags.")
	}
	if b.QualityProfileID != nil {
		if _, err := db.GetLibraryQualityProfile(ctx, pool, *b.QualityProfileID, models.MediaMovie); err != nil {
			return fmt.Errorf("Invalid qualityProfileId.")
		}
	}
	if b.Path != nil && len(b.MovieIDs) != 1 {
		return fmt.Errorf("A path can only be set on one movie.")
	}
	return nil
}

// handleEditMovies implements PUT /api/v1/movies/editor, for one movie or
// many, as Radarr's Edit dialogs and Set Tags do.
func (s *Server) handleEditMovies(w http.ResponseWriter, r *http.Request) {
	var body movieEditorBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	ctx := r.Context()
	if err := body.valid(ctx, s.DB); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	library, err := s.moviesByIDs(ctx, body.MovieIDs)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	for _, movie := range library {
		original := movie
		from := movieDir(movie)
		set(&movie.Monitored, body.Monitored)
		set(&movie.QualityProfileID, body.QualityProfileID)
		set(&movie.MinimumAvailability, body.MinimumAvailability)

		to := from
		if body.RootFolder != nil && *body.RootFolder != movie.RootFolder {
			root, err := resolveRootFolder(ctx, s.DB, *body.RootFolder)
			if err != nil || *body.RootFolder == "" {
				writeError(w, http.StatusBadRequest, "Invalid rootFolderPath.")
				return
			}
			movie.RootFolder, to = root, filepath.Join(root, filepath.Base(from))
			movie.FolderPath = to
		}
		if body.Path != nil && filepath.Clean(*body.Path) != filepath.Clean(from) {
			to = filepath.Clean(*body.Path)
			root, problem := s.newMoviePath(ctx, movie.ID, to)
			if problem != "" {
				writeError(w, http.StatusBadRequest, problem)
				return
			}
			movie.RootFolder, movie.FolderPath = root, to
		}
		moveAcross := false
		if to != from && body.MoveFiles {
			var err error
			if moveAcross, err = s.moveMovieFolder(ctx, original, to); err != nil {
				applog.Warnf("Movies", "moving %q: %v", movie.Title, err)
				writeError(w, http.StatusBadRequest, "Unable to move the movie folder: "+err.Error())
				return
			}
		}
		// A folder on another drive is copied in the background, and the new
		// path recorded once everything is there.
		if moveAcross {
			movie.RootFolder, movie.FolderPath = original.RootFolder, original.FolderPath
		}
		if err := db.UpdateMovie(ctx, s.DB, movie); err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to update this movie.")
			return
		}
		if body.ApplyTags != "" {
			if err := db.ApplyMovieTags(ctx, s.DB, movie.ID, body.Tags, body.ApplyTags); err != nil {
				writeError(w, http.StatusInternalServerError, "Unable to update tags.")
				return
			}
		}
		if moveAcross {
			s.moveMovieCommand(original, to)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
