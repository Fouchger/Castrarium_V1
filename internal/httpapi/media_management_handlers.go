// The settings behind Settings > Media Management, as Sonarr's and Radarr's
// config/mediamanagement and config/naming APIs.

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/naming"
)

// rootFolderPaths lists the folders a recycle bin must stay out of. Folders
// of no particular type, such as the built-in /data which holds all the
// others, are not libraries.
func (s *Server) rootFolderPaths(ctx context.Context) ([]string, error) {
	folders, err := db.ListRootFolders(ctx, s.DB)
	var out []string
	for _, f := range folders {
		if f.MediaType == "other" {
			continue
		}
		out = append(out, f.Path)
	}
	return out, err
}

// fieldErrors is the response to settings which cannot be saved.
type fieldErrors struct {
	Message string            `json:"message"`
	Errors  map[string]string `json:"errors"`
}

func (s *Server) handleGetMediaManagement(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, mediamanage.Current())
}

// handleSaveMediaManagement implements PUT /api/v1/settings/mediamanagement.
// Fields left out keep their values.
func (s *Server) handleSaveMediaManagement(w http.ResponseWriter, r *http.Request) {
	settings := mediamanage.Current()
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	roots, err := s.rootFolderPaths(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve root folders.")
		return
	}
	if problems := settings.Validate(roots); len(problems) > 0 {
		writeJSON(w, http.StatusBadRequest, fieldErrors{"Unable to save these settings.", problems})
		return
	}
	if err := db.SaveMediaManagement(r.Context(), s.DB, settings); err != nil {
		applog.Warnf("Settings", "saving media management: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to save these settings.")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleGetNaming(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, naming.Current())
}

func (s *Server) handleSaveNaming(w http.ResponseWriter, r *http.Request) {
	config := naming.Current()
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if problems := config.Validate(); len(problems) > 0 {
		writeJSON(w, http.StatusBadRequest, fieldErrors{"Unable to save the naming settings.", problems})
		return
	}
	if err := db.SaveNaming(r.Context(), s.DB, config); err != nil {
		applog.Warnf("Settings", "saving naming: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to save the naming settings.")
		return
	}
	writeJSON(w, http.StatusOK, config)
}

// handleNamingExamples implements GET /api/v1/settings/naming/examples: the
// names the settings in the query would give, saved or not.
func (s *Server) handleNamingExamples(w http.ResponseWriter, r *http.Request) {
	config := naming.Current()
	q := r.URL.Query()
	for name, field := range map[string]*string{
		"customColonReplacementFormat": &config.CustomColonReplacementFormat,
		"standardEpisodeFormat":        &config.StandardEpisodeFormat,
		"dailyEpisodeFormat":           &config.DailyEpisodeFormat,
		"animeEpisodeFormat":           &config.AnimeEpisodeFormat,
		"seriesFolderFormat":           &config.SeriesFolderFormat,
		"seasonFolderFormat":           &config.SeasonFolderFormat,
		"specialsFolderFormat":         &config.SpecialsFolderFormat,
		"standardMovieFormat":          &config.StandardMovieFormat,
		"movieFolderFormat":            &config.MovieFolderFormat,
	} {
		if q.Has(name) {
			*field = q.Get(name)
		}
	}
	if q.Has("replaceIllegalCharacters") {
		config.ReplaceIllegalCharacters = q.Get("replaceIllegalCharacters") == "true"
	}
	if n, err := strconv.Atoi(q.Get("colonReplacementFormat")); err == nil {
		config.ColonReplacementFormat = n
	}
	if n, err := strconv.Atoi(q.Get("multiEpisodeStyle")); err == nil {
		config.MultiEpisodeStyle = n
	}
	writeJSON(w, http.StatusOK, config.Sample())
}
