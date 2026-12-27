// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/Radarr.Api.V3/Collections/CollectionController.cs. See
// THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/go-chi/chi/v5"
)

type collectionResource struct {
	models.MovieCollection
	// ID is the TMDB id.
	ID            int                      `json:"id"`
	SortTitle     string                   `json:"sortTitle"`
	Movies        []models.CollectionMovie `json:"movies"`
	MissingMovies int                      `json:"missingMovies"`
	// The names the first Collections page read.
	Name         string `json:"name"`
	TotalParts   int    `json:"totalParts"`
	OwnedParts   int    `json:"ownedParts"`
	MissingParts int    `json:"missingParts"`
}

// collectionSortTitle drops a leading article, as Radarr sorts titles.
func collectionSortTitle(title string) string {
	t := strings.ToLower(title)
	for _, article := range []string{"the ", "a ", "an "} {
		if rest, found := strings.CutPrefix(t, article); found {
			return rest
		}
	}
	return t
}

func collectionResourceOf(c models.MovieCollection, movies []models.CollectionMovie, now time.Time) collectionResource {
	out := collectionResource{MovieCollection: c, ID: c.TmdbID, SortTitle: collectionSortTitle(c.Title), Movies: []models.CollectionMovie{}}
	for _, m := range movies {
		m.Status = movieStatus(m.InCinemas, m.DigitalRelease, m.PhysicalRelease, now)
		m.Folder = filepath.Base(mediaimport.MovieFolder("", m.Title, m.Year))
		minimum := m.MinimumAvailability
		if !m.IsExisting {
			minimum = c.MinimumAvailability
		}
		m.IsAvailable = autosearch.IsAvailable(minimum, m.InCinemas, m.DigitalRelease, m.PhysicalRelease, now)
		if m.IsExisting {
			out.OwnedParts++
		}
		if !m.IsExisting && !m.IsExcluded {
			out.MissingMovies++
		}
		out.Movies = append(out.Movies, m)
	}
	out.Name, out.TotalParts, out.MissingParts = c.Title, len(out.Movies), out.MissingMovies
	return out
}

// handleListCollections implements GET /api/v1/collections, served from the
// database. Collections never read from TMDB are refreshed in the background.
func (s *Server) handleListCollections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func() { writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.") }
	if err := db.EnsureMovieCollections(ctx, s.DB); err != nil {
		fail()
		return
	}
	stored, err := db.ListMovieCollections(ctx, s.DB)
	if err != nil {
		fail()
		return
	}
	movies, err := db.ListCollectionMovies(ctx, s.DB, 0)
	if err != nil {
		fail()
		return
	}
	out := []collectionResource{}
	unread := false
	now := time.Now()
	for _, c := range stored {
		unread = unread || c.LastInfoSync == nil
		out = append(out, collectionResourceOf(c, movies[c.TmdbID], now))
	}
	slices.SortStableFunc(out, func(a, b collectionResource) int { return strings.Compare(a.SortTitle, b.SortTitle) })
	if unread && !collectionRefreshRunning() {
		startCollectionRefresh(s.DB, nil, false)
	}
	writeJSON(w, http.StatusOK, out)
}

// collectionEdit is what Radarr's Edit Collection dialog and collection
// editor change. Absent fields are left alone.
type collectionEdit struct {
	CollectionIDs       []int   `json:"collectionIds"`
	Monitored           *bool   `json:"monitored"`
	QualityProfileID    *int    `json:"qualityProfileId"`
	MinimumAvailability *string `json:"minimumAvailability"`
	RootFolder          *string `json:"rootFolderPath"`
	SearchOnAdd         *bool   `json:"searchOnAdd"`
	Tags                *[]int  `json:"tags"`
	// MonitorMovies (bulk only) monitors the collections' library movies.
	MonitorMovies *bool `json:"monitorMovies"`
}

// editCollections applies b to the collections, writing the error itself and
// reporting whether it succeeded.
func (s *Server) editCollections(w http.ResponseWriter, r *http.Request, b collectionEdit) ([]models.MovieCollection, bool) {
	ctx := r.Context()
	bad := func(message string) ([]models.MovieCollection, bool) {
		writeError(w, http.StatusBadRequest, message)
		return nil, false
	}
	if b.MinimumAvailability != nil && !minimumAvailabilities[*b.MinimumAvailability] {
		return bad("Invalid minimumAvailability.")
	}
	if b.QualityProfileID != nil {
		if _, err := db.GetQualityProfile(ctx, s.DB, *b.QualityProfileID); err != nil {
			return bad("Invalid qualityProfileId.")
		}
	}
	if b.RootFolder != nil && *b.RootFolder != "" {
		if _, err := resolveRootFolder(ctx, s.DB, *b.RootFolder); err != nil {
			return bad("Invalid rootFolderPath.")
		}
	}
	if err := db.EnsureMovieCollections(ctx, s.DB); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.")
		return nil, false
	}
	var collections []models.MovieCollection
	for _, id := range b.CollectionIDs {
		c, err := db.GetMovieCollection(ctx, s.DB, id)
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Collection not found.")
			return nil, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.")
			return nil, false
		}
		set(&c.Monitored, b.Monitored)
		set(&c.QualityProfileID, b.QualityProfileID)
		set(&c.MinimumAvailability, b.MinimumAvailability)
		set(&c.SearchOnAdd, b.SearchOnAdd)
		if b.RootFolder != nil && *b.RootFolder != "" {
			c.RootFolder = *b.RootFolder
		}
		if c.Monitored && c.RootFolder == "" {
			return bad("Choose a root folder for " + c.Title + ".")
		}
		collections = append(collections, c)
	}
	for _, c := range collections {
		err := db.SetMovieCollection(ctx, s.DB, c)
		if err == nil && b.Tags != nil {
			err = db.ApplyCollectionTags(ctx, s.DB, c.TmdbID, *b.Tags)
		}
		if err == nil && b.MonitorMovies != nil {
			err = db.SetCollectionMoviesMonitored(ctx, s.DB, c.TmdbID, *b.MonitorMovies)
		}
		if err != nil {
			applog.Warnf("Collections", "updating collection %d: %v", c.TmdbID, err)
			writeError(w, http.StatusInternalServerError, "Unable to update this collection.")
			return nil, false
		}
	}
	return collections, true
}

// writeCollections replies with the collections as they are now.
func (s *Server) writeCollections(w http.ResponseWriter, r *http.Request, ids []models.MovieCollection) []collectionResource {
	out := []collectionResource{}
	now := time.Now()
	for _, edited := range ids {
		c, err := db.GetMovieCollection(r.Context(), s.DB, edited.TmdbID)
		var movies map[int][]models.CollectionMovie
		if err == nil {
			movies, err = db.ListCollectionMovies(r.Context(), s.DB, edited.TmdbID)
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Updated, but the collection could not be read back.")
			return nil
		}
		out = append(out, collectionResourceOf(c, movies[c.TmdbID], now))
	}
	return out
}

// handleUpdateCollection implements PUT /api/v1/collections/{id}.
func (s *Server) handleUpdateCollection(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	var body collectionEdit
	if err != nil || json.NewDecoder(r.Body).Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	body.CollectionIDs, body.MonitorMovies = []int{id}, nil
	edited, ok := s.editCollections(w, r, body)
	if !ok {
		return
	}
	if body.Monitored != nil && *body.Monitored {
		startCollectionRefresh(s.DB, []int{id}, false)
	}
	if out := s.writeCollections(w, r, edited); out != nil {
		writeJSON(w, http.StatusOK, out[0])
	}
}

// handleUpdateCollections implements PUT /api/v1/collections, Radarr's
// collection editor.
func (s *Server) handleUpdateCollections(w http.ResponseWriter, r *http.Request) {
	var body collectionEdit
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.CollectionIDs) == 0 {
		writeError(w, http.StatusBadRequest, "A valid collectionIds is required.")
		return
	}
	edited, ok := s.editCollections(w, r, body)
	if !ok {
		return
	}
	startCollectionRefresh(s.DB, nil, false)
	if out := s.writeCollections(w, r, edited); out != nil {
		writeJSON(w, http.StatusOK, out)
	}
}

// handleSetCollectionMonitored implements PUT
// /api/v1/collections/{id}/monitor.
func (s *Server) handleSetCollectionMonitored(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	var body setMonitoredBody
	if err != nil || json.NewDecoder(r.Body).Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if _, ok := s.editCollections(w, r, collectionEdit{CollectionIDs: []int{id}, Monitored: &body.Monitored}); !ok {
		return
	}
	if body.Monitored {
		startCollectionRefresh(s.DB, []int{id}, false)
	}
	w.WriteHeader(http.StatusNoContent)
}
