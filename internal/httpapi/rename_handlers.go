package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
)

// invalidFilenameCharsForLookup mirrors internal/mediaimport's own
// unexported invalidFilenameChars -- see sanitizeForLookup's own doc
// comment on why this is duplicated rather than shared.
var invalidFilenameCharsForLookup = regexp.MustCompile(`[<>:"/\\|?*]`)

// findVideoFile returns the one video file directly inside dir, the
// manual-rename handlers' way of finding a movie's current file without
// Castrarium storing a file path anywhere (see issue #392's own scope
// note: the naming convention is the only record of where a file is). Only
// right for a directory with exactly one title in it, which is true for a
// movie's own folder but not a season folder shared by several episodes --
// see findEpisodeVideoFile for that case.
func findVideoFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() || !videoExtensions[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		return filepath.Join(dir, e.Name()), nil
	}
	return "", os.ErrNotExist
}

// findEpisodeVideoFile is findVideoFile's season-folder counterpart: a
// season folder holds one file per episode, so it picks the one whose name
// contains "SxxEyy" for season/episode rather than just the first video
// file found, which would otherwise match the wrong episode whenever a
// season has more than one.
func findEpisodeVideoFile(dir string, season, episode int) (string, error) {
	marker := strings.ToLower(fmt.Sprintf("s%02de%02d", season, episode))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() || !videoExtensions[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		if strings.Contains(strings.ToLower(e.Name()), marker) {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", os.ErrNotExist
}

// relocateTorrentIfGrabbed points qbittorrent at renamedPath, the same way
// pointTorrentAtImportedFile does for an auto-import, for whichever
// torrent movieOrEpisodeHash names -- if there's no grab record, or that
// torrent isn't present anymore, renaming the file on disk has already
// succeeded and this is simply skipped rather than failing the rename.
func relocateTorrentIfGrabbed(ctx context.Context, hash, oldPath, renamedPath string) {
	if hash == "" {
		return
	}
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return
	}
	pointTorrentAtImportedFile(ctx, client, hash, oldPath, renamedPath)
}

// handleRenameMovie implements POST /api/v1/movies/{id}/rename (#392): the
// manual "Rename Files" action, recomputing a movie's canonical filename
// from its current title/year and renaming it in place.
func (s *Server) handleRenameMovie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	movie, err := db.GetMovieLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	if !movie.HasFile {
		writeError(w, http.StatusBadRequest, "This movie has no file to rename.")
		return
	}

	dir := filepath.Join(movie.RootFolder, sanitizeForLookup(movie.Title, movie.Year))
	existingPath, err := findVideoFile(dir)
	if err != nil {
		writeError(w, http.StatusNotFound, "Could not find this movie's file on disk.")
		return
	}

	newPath, err := mediaimport.RenameMovie(existingPath, movie.RootFolder, movie.Title, movie.Year)
	if err != nil {
		applog.Warnf("Movies", "handleRenameMovie: renaming movie %d: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Unable to rename the file.")
		return
	}

	if history, err := db.FindLatestGrab(r.Context(), s.DB, id); err == nil {
		relocateTorrentIfGrabbed(r.Context(), history.TorrentHash, existingPath, newPath)
	}

	writeJSON(w, http.StatusOK, struct {
		Path string `json:"path"`
	}{Path: newPath})
}

// handleRenameEpisode implements POST
// /api/v1/series/episodes/{id}/rename (#392): RenameMovie's per-episode
// counterpart.
func (s *Server) handleRenameEpisode(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	episode, err := db.GetEpisodeByID(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}
	if !episode.HasFile {
		writeError(w, http.StatusBadRequest, "This episode has no file to rename.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, episode.SeriesID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}

	newPath, err := renameEpisodeFile(r.Context(), s.DB, series, episode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to rename the file.")
		return
	}

	writeJSON(w, http.StatusOK, struct {
		Path string `json:"path"`
	}{Path: newPath})
}

// handleRenameSeries implements POST /api/v1/series/{id}/rename (#392): a
// series has no single file of its own, so this renames every episode it
// already has a file for, in one action.
func (s *Server) handleRenameSeries(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}
	episodes, err := db.ListEpisodesWithFilesForSeries(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to list this series' episodes.")
		return
	}

	renamed := 0
	for _, episode := range episodes {
		if season := queryInt(r, "season"); season != nil && *season != episode.SeasonNumber {
			continue
		}
		if _, err := renameEpisodeFile(r.Context(), s.DB, series, episode); err != nil {
			applog.Warnf("Series", "handleRenameSeries: renaming episode %d: %v", episode.ID, err)
			continue
		}
		renamed++
	}

	s.scanSeries(r.Context(), series)

	writeJSON(w, http.StatusOK, struct {
		Renamed int `json:"renamed"`
		Total   int `json:"total"`
	}{Renamed: renamed, Total: len(episodes)})
}

// renameEpisodeFile finds episode's current file under series' root
// folder, renames it to the canonical name, and keeps qbittorrent pointed
// at it if it was grabbed. Shared by handleRenameEpisode (one episode) and
// handleRenameSeries (every episode with a file).
func renameEpisodeFile(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry, episode models.Episode) (string, error) {
	dir := seriesDir(series)
	if series.SeasonFolder {
		dir = filepath.Join(dir, "Season "+pad2(episode.SeasonNumber))
	}
	existingPath, err := findEpisodeVideoFile(dir, episode.SeasonNumber, episode.EpisodeNumber)
	if err != nil {
		return "", err
	}

	newPath, err := mediaimport.RenameEpisode(existingPath, seriesDir(series), series.Title, series.Year, episode.SeasonNumber, episode.EpisodeNumber, series.SeasonFolder)
	if err != nil {
		return "", err
	}

	if history, err := db.FindLatestEpisodeGrab(ctx, pool, episode.ID); err == nil {
		relocateTorrentIfGrabbed(ctx, history.TorrentHash, existingPath, newPath)
	}
	return newPath, nil
}

// sanitizeForLookup mirrors mediaimport's own unexported naming formula
// just enough to locate a title's current folder; mediaimport.RenameMovie/
// RenameEpisode independently recompute the same thing for the actual
// rename, which is what matters if this and that formula ever drift.
func sanitizeForLookup(title string, year int) string {
	name := title
	if year > 0 {
		name = title + " (" + strconv.Itoa(year) + ")"
	}
	return invalidFilenameCharsForLookup.ReplaceAllString(strings.TrimSpace(name), "")
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
