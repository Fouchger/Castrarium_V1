// The episode dialog's file card, ported from Sonarr's EpisodeSummary
// (GPL-3.0), https://github.com/Sonarr/Sonarr (commit f8e9c8e).
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package httpapi

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediainfo"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
)

type episodeFileResponse struct {
	// Status is "downloaded", "missing" (recorded but not on disk),
	// "unavailable" (the series folder cannot be read) or "none".
	Status       string          `json:"status"`
	Path         string          `json:"path,omitempty"`
	Folder       string          `json:"folder"`
	Size         int64           `json:"size"`
	Quality      string          `json:"quality,omitempty"`
	CutoffUnmet  bool            `json:"cutoffUnmet"`
	ReleaseGroup string          `json:"releaseGroup,omitempty"`
	MediaInfo    *mediainfo.Info `json:"mediaInfo,omitempty"`
}

var releaseGroupPattern = regexp.MustCompile(`-([A-Za-z0-9]{2,15})(?:\[[^\]]*\])?$`)

// releaseGroup reads the group a release name ends with, as in
// "Show.S01E01.1080p.WEB-DL-GROUP.mkv".
func releaseGroup(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	m := releaseGroupPattern.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	switch strings.ToUpper(m[1]) {
	// The tail of WEB-DL, or of a quality such as WEBDL-1080p.
	case "DL", "RIP", "480P", "576P", "720P", "1080P", "2160P":
		return ""
	}
	return m[1]
}

// findEpisodeFile looks through a series' folder for the file holding an
// episode, for one marked downloaded before its path was recorded.
func (s *Server) findEpisodeFile(ctx context.Context, series models.SeriesLibraryEntry, episodeID int) string {
	files, err := seriesVideoFiles(seriesDir(series))
	if err != nil {
		return ""
	}
	for _, file := range files {
		for _, id := range s.matchEpisodes(ctx, series, filepath.Base(file)) {
			if id == episodeID {
				return file
			}
		}
	}
	return ""
}

// handleGetEpisodeFile implements GET /api/v1/series/{id}/episodes/{episodeId}/file.
// It looks at the disk each time, so the answer is never out of date.
func (s *Server) handleGetEpisodeFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	episodeID, err2 := strconv.Atoi(chi.URLParam(r, "episodeId"))
	if err != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	series, err := db.GetSeriesLibraryEntry(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Series not found.")
		return
	}
	episodes, err := db.ListSeriesEpisodes(r.Context(), s.DB, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve episodes.")
		return
	}
	var episode *models.SeriesEpisode
	for i := range episodes {
		if episodes[i].ID == episodeID {
			episode = &episodes[i]
		}
	}
	if episode == nil {
		writeError(w, http.StatusNotFound, "Episode not found.")
		return
	}

	res := episodeFileResponse{Status: "none", Folder: seriesDir(series)}
	if !episode.HasFile {
		writeJSON(w, http.StatusOK, res)
		return
	}
	res.Quality = episode.Quality
	if stored, err := db.GetEpisodeByID(r.Context(), s.DB, episodeID); err == nil {
		res.CutoffUnmet = stored.Profile.CutoffUnmet(stored.FileQuality)
	}

	path := episode.Path
	info, statErr := os.Stat(path)
	if path == "" || statErr != nil {
		path = s.findEpisodeFile(r.Context(), series, episodeID)
		info, statErr = os.Stat(path)
	}
	if statErr != nil {
		res.Status = "missing"
		res.Path = episode.Path
		if _, err := os.Stat(series.RootFolder); err != nil || dirIsEmpty(series.RootFolder) {
			res.Status = "unavailable"
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	res.Status, res.Path, res.Size = "downloaded", path, info.Size()
	res.ReleaseGroup = releaseGroup(path)
	if path != episode.Path || info.Size() != episode.Size {
		if err := db.SetEpisodeFile(r.Context(), s.DB, episodeID, path, info.Size()); err != nil {
			applog.Warnf("Series", "recording the file of episode %d: %v", episodeID, err)
		}
	}
	if mediamanage.Current().EnableMediaInfo {
		if res.MediaInfo, err = mediainfo.ProbeEpisode(r.Context(), path); err != nil {
			applog.Warnf("Series", "reading media info: %v", err)
		}
	}
	writeJSON(w, http.StatusOK, res)
}

var reconcileSeries sync.Mutex

// reconcileSeriesFiles scans a series when an episode marked downloaded has
// no file where one is recorded, so the page never lists a file that is gone.
// The scan leaves things as they are if the series folder cannot be read.
func (s *Server) reconcileSeriesFiles(ctx context.Context, series models.SeriesLibraryEntry) {
	// The page asks for the series and its episodes at once; one scan will do.
	reconcileSeries.Lock()
	defer reconcileSeries.Unlock()
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		return
	}
	for _, e := range episodes {
		if !e.HasFile {
			continue
		}
		if _, err := os.Stat(e.Path); err != nil {
			s.scanSeries(ctx, series)
			return
		}
	}
}
