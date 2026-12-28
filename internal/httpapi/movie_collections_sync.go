// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Movies/RefreshCollectionService.cs. See
// THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Replaced in tests, which have no TMDB.
var (
	fetchCollection      = tmdb.GetCollectionDetails
	fetchCollectionMovie = tmdb.GetMovieDetails
)

// collectionStale is how old a collection's TMDB data may get before a
// scheduled refresh reads it again.
const collectionStale = 15 * 24 * time.Hour

// refreshing keeps two refreshes from adding the same movies at once.
var refreshing sync.Mutex

const refreshCollectionsName = "RefreshCollections"

// collectionRefreshRunning reports whether a refresh of every collection is
// under way.
func collectionRefreshRunning() bool {
	return slices.ContainsFunc(movieCommandList(), func(c movieCommand) bool {
		return c.Name == refreshCollectionsName && c.Status == "started"
	})
}

// startCollectionRefresh runs RefreshCollections in the background and
// returns the command's id.
func startCollectionRefresh(pool *pgxpool.Pool, ids []int, manual bool) int {
	return runMovieCommand(refreshCollectionsName, []int{}, func(ctx context.Context, progress func(string)) (string, error) {
		return "", RefreshCollections(ctx, pool, ids, manual, progress)
	})
}

// RefreshCollections is Radarr's command of that name. The named collections,
// or with no ids all of them, are read from TMDB again (all of them only when
// manual or stale) and monitored ones get their released movies added.
func RefreshCollections(ctx context.Context, pool *pgxpool.Pool, ids []int, manual bool, progress func(string)) error {
	refreshing.Lock()
	defer refreshing.Unlock()
	if err := db.EnsureMovieCollections(ctx, pool); err != nil {
		return err
	}
	collections, err := db.ListMovieCollections(ctx, pool)
	if err != nil {
		return err
	}
	var failed []string
	for _, c := range collections {
		if len(ids) > 0 && !slices.Contains(ids, c.TmdbID) {
			continue
		}
		name := c.Title
		if name == "" {
			name = "collection " + strconv.Itoa(c.TmdbID)
		}
		if manual || c.LastInfoSync == nil || time.Since(*c.LastInfoSync) > collectionStale {
			progress("Updating info for " + name)
			removed, err := refreshCollectionInfo(ctx, pool, c)
			if err != nil {
				applog.Warnf("Collections", "refreshing %s: %v", name, err)
				failed = append(failed, name)
			}
			if removed {
				continue
			}
		}
		if c.Monitored {
			if err := syncCollection(ctx, pool, c.TmdbID); err != nil {
				applog.Warnf("Collections", "syncing %s: %v", name, err)
				failed = append(failed, name)
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("Unable to refresh %s.", strings.Join(slices.Compact(failed), ", "))
	}
	return nil
}

// refreshCollectionInfo stores a collection's details and movies from TMDB,
// and removes a collection TMDB no longer has.
func refreshCollectionInfo(ctx context.Context, pool *pgxpool.Pool, c models.MovieCollection) (removed bool, err error) {
	details, err := fetchCollection(c.TmdbID)
	if err != nil {
		if strings.HasSuffix(err.Error(), "status 404") {
			return true, errors.Join(err, db.RemoveMovieCollection(ctx, pool, c.TmdbID))
		}
		return false, err
	}
	known, err := db.ListCollectionMovies(ctx, pool, c.TmdbID)
	if err != nil {
		return false, err
	}
	movies := make([]models.CollectionMovie, 0, len(details.Parts))
	for _, part := range details.Parts {
		m := models.CollectionMovie{
			TmdbID: part.ID, Title: part.Title, Year: releaseYear(part.ReleaseDate), Overview: part.Overview,
			PosterPath: part.PosterPath, InCinemas: dateOnly(part.ReleaseDate), TmdbRating: part.VoteAverage, TmdbVotes: part.VoteCount,
		}
		if d, err := fetchCollectionMovie(part.ID); err == nil {
			meta := movieMetadata(d)
			m.InCinemas, m.DigitalRelease, m.PhysicalRelease = meta.InCinemas, meta.DigitalRelease, meta.PhysicalRelease
			m.Runtime, m.Genres, m.Certification = meta.Runtime, meta.Genres, meta.Certification
			m.ImdbID, m.YoutubeTrailerID = meta.ImdbID, meta.YoutubeTrailerID
		} else if i := slices.IndexFunc(known[c.TmdbID], func(k models.CollectionMovie) bool { return k.TmdbID == part.ID }); i >= 0 {
			// Keep what an earlier refresh read.
			m = known[c.TmdbID][i]
		}
		movies = append(movies, m)
	}
	c.Title, c.Overview, c.PosterPath, c.BackdropPath = details.Name, details.Overview, details.PosterPath, details.BackdropPath
	return false, db.SetCollectionInfo(ctx, pool, c, movies)
}

// syncCollection adds a monitored collection's movies that are in cinemas or
// released and that the library doesn't have. Excluded and blocklisted titles
// stay out.
func syncCollection(ctx context.Context, pool *pgxpool.Pool, tmdbID int) error {
	// Read again: the options may have changed since the refresh began.
	c, err := db.GetMovieCollection(ctx, pool, tmdbID)
	if err != nil || !c.Monitored {
		return err
	}
	movies, err := db.ListCollectionMovies(ctx, pool, tmdbID)
	if err != nil {
		return err
	}
	var added []models.MovieLibraryEntry
	for _, part := range movies[tmdbID] {
		status := movieStatus(part.InCinemas, part.DigitalRelease, part.PhysicalRelease, time.Now())
		if part.IsExisting || part.IsExcluded || (status != "inCinemas" && status != "released") {
			continue
		}
		media, err := db.GetMediaByTmdb(ctx, pool, "movie", part.TmdbID)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return err
		}
		if err == nil && media.Status == models.MediaStatusBlocklisted {
			continue
		}
		if c.RootFolder == "" {
			return errors.New("the collection has no root folder")
		}
		entry, err := db.AddMovieToLibrary(ctx, pool, part.TmdbID, part.Title, part.Year, part.PosterPath, c.QualityProfileID, c.RootFolder)
		if errors.Is(err, db.ErrAlreadyInLibrary) {
			continue
		}
		if err != nil {
			return err
		}
		if err := db.SetMovieImportOptions(ctx, pool, entry.ID, "", true, c.MinimumAvailability); err != nil {
			return err
		}
		if len(c.Tags) > 0 {
			if err := db.ApplyMovieTags(ctx, pool, entry.ID, c.Tags, "add"); err != nil {
				return err
			}
		}
		if d, err := fetchCollectionMovie(part.TmdbID); err == nil {
			if err := db.SetMovieMetadata(ctx, pool, entry.ID, movieMetadata(d)); err != nil {
				return err
			}
		}
		publishMovieAdded(ctx, pool, entry)
		added = append(added, entry)
		applog.Infof("Collections", "added %q from monitored collection %q", part.Title, c.Title)
	}
	if c.SearchOnAdd && len(added) > 0 {
		(&Server{DB: pool}).searchMovies(added, false)
	}
	return nil
}

// SyncMonitoredCollections is Radarr's scheduled RefreshCollections.
func SyncMonitoredCollections(ctx context.Context, pool *pgxpool.Pool) {
	if err := RefreshCollections(ctx, pool, nil, false, func(string) {}); err != nil {
		applog.Warnf("Collections", "scheduled refresh: %v", err)
	}
}

// monitorCollection stores a collection as monitored and refreshes it in the
// background.
func (s *Server) monitorCollection(ctx context.Context, c models.MovieCollection) error {
	if err := db.MonitorMovieCollection(ctx, s.DB, c); err != nil {
		return err
	}
	startCollectionRefresh(s.DB, []int{c.TmdbID}, false)
	return nil
}
