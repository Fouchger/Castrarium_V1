// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Movies/RefreshCollectionService.cs
// (SyncCollectionMovies). See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// releasedBy reports whether a TMDB release date is today or earlier.
func releasedBy(date string, now time.Time) bool {
	return date != "" && date <= now.Format("2006-01-02")
}

// syncCollection adds a monitored collection's released movies that the
// library doesn't have. Blocklisted titles stay out.
func syncCollection(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection) error {
	details, err := tmdb.GetCollectionDetails(c.TmdbID)
	if err != nil {
		return err
	}
	for _, part := range details.Parts {
		if !releasedBy(part.ReleaseDate, time.Now()) {
			continue
		}
		media, err := db.GetMediaByTmdb(ctx, pool, "movie", part.ID)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return err
		}
		if err == nil && media.Status == models.MediaStatusBlocklisted {
			continue
		}
		excluded, err := db.IsImportExcluded(ctx, pool, part.ID)
		if err != nil {
			return err
		}
		if excluded {
			continue
		}
		entry, err := db.AddMovieToLibrary(ctx, pool, part.ID, part.Title, releaseYear(part.ReleaseDate), part.PosterPath, c.QualityProfileID, c.RootFolder)
		if errors.Is(err, db.ErrAlreadyInLibrary) {
			continue
		}
		if err != nil {
			return err
		}
		if err := db.SetMovieImportOptions(ctx, pool, entry.ID, "", true, c.MinimumAvailability); err != nil {
			return err
		}
		refreshMovie(ctx, pool, entry.ID, part.ID)
		applog.Infof("Collections", "added %q from monitored collection %q", part.Title, details.Name)
	}
	return nil
}

// SyncMonitoredCollections is Radarr's scheduled RefreshCollections.
func SyncMonitoredCollections(ctx context.Context, pool *pgxpool.Pool) {
	collections, err := db.ListMovieCollections(ctx, pool)
	if err != nil {
		applog.Warnf("Collections", "listing collections: %v", err)
		return
	}
	for _, c := range collections {
		if !c.Monitored {
			continue
		}
		if err := syncCollection(ctx, pool, c); err != nil {
			applog.Warnf("Collections", "syncing collection %d: %v", c.TmdbID, err)
		}
	}
}

// monitorCollection stores a collection as monitored and syncs it in the
// background.
func (s *Server) monitorCollection(ctx context.Context, c models.MovieCollection) error {
	c.Monitored = true
	if err := db.SetMovieCollection(ctx, s.DB, c); err != nil {
		return err
	}
	go func() {
		if err := syncCollection(context.Background(), s.DB, c); err != nil {
			applog.Warnf("Collections", "syncing collection %d: %v", c.TmdbID, err)
		}
	}()
	return nil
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
	stored, err := db.ListMovieCollections(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve collections.")
		return
	}
	c := models.MovieCollection{TmdbID: id, MinimumAvailability: "released"}
	for _, existing := range stored {
		if existing.TmdbID == id {
			c = existing
		}
	}
	// A collection monitored for the first time takes the options of one
	// of its movies already in the library.
	if body.Monitored && c.RootFolder == "" {
		movies, err := db.ListMovieLibrary(r.Context(), s.DB)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve the movie library.")
			return
		}
		for _, m := range movies {
			details, err := tmdb.GetMovieDetails(m.TmdbID)
			if err == nil && m.RootFolder != "" && details.Collection != nil && details.Collection.ID == id {
				c.QualityProfileID, c.RootFolder, c.MinimumAvailability = m.QualityProfileID, m.RootFolder, m.MinimumAvailability
				break
			}
		}
	}
	if c.RootFolder == "" {
		writeError(w, http.StatusBadRequest, "No movie from this collection is in a library folder.")
		return
	}
	if body.Monitored {
		err = s.monitorCollection(r.Context(), c)
	} else {
		c.Monitored = false
		err = db.SetMovieCollection(r.Context(), s.DB, c)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to update this collection.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
