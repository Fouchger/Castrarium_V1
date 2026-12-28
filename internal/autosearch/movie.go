// Searching for one movie and grabbing the best release, Radarr's
// MovieSearchService.cs and ProcessDownloadDecisions.cs. Ported from Radarr
// (GPL-3.0). See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package autosearch

import (
	"context"
	"fmt"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// GrabFunc hands a release to internal/httpapi.GrabMovieRelease — see the
// package doc comment for why this is a function value.
type GrabFunc func(ctx context.Context, movieID int, grab models.ReleaseGrab) error

// MovieSearchFunc searches one indexer for a movie
// (internal/httpapi.SearchMovieIndexer).
type MovieSearchFunc func(ctx context.Context, ix db.Indexer, query indexers.MovieQuery) ([]indexers.Release, error)

// QueuedFunc returns the grab of a movie that is still downloading.
type QueuedFunc func(ctx context.Context, movieID int) (models.DownloadHistoryEntry, bool)

// MovieSearcher is what searching for movies needs.
type MovieSearcher struct {
	Pool   *pgxpool.Pool
	Search MovieSearchFunc
	Grab   GrabFunc
	Queued QueuedFunc
}

// IndexerFailure is an indexer that could not be searched.
type IndexerFailure struct {
	IndexerName string `json:"indexerName"`
	Error       string `json:"error"`
}

// context gathers what a movie's releases are judged against.
func (s MovieSearcher) context(ctx context.Context, movie models.MovieLibraryEntry) (MovieContext, indexers.MovieQuery, error) {
	m := MovieContext{Movie: movie, Titles: []string{movie.Title}}
	query := indexers.MovieQuery{Title: movie.Title, Year: movie.Year, TmdbID: movie.TmdbID}
	meta, err := db.GetMovieSearchMetadata(ctx, s.Pool, movie.ID)
	if err != nil {
		return m, query, err
	}
	m.ImdbID, m.OriginalLanguage, query.ImdbID = meta.ImdbID, meta.OriginalLanguage, meta.ImdbID
	tags, err := db.MovieTagIDs(ctx, s.Pool, movie.ID)
	if err != nil {
		return m, query, err
	}
	if m.Rules, err = loadRules(ctx, s.Pool, models.MediaMovie, tags); err != nil {
		return m, query, err
	}
	m.Runtime = meta.Runtime
	if meta.OriginalTitle != "" {
		m.Titles = append(m.Titles, meta.OriginalTitle)
	}
	// Alternative titles only widen what matches, so TMDB being away is fine.
	if details, err := tmdb.GetMovieDetails(movie.TmdbID); err == nil {
		if details.Runtime > 0 {
			m.Runtime = details.Runtime
		}
		for _, t := range details.AlternativeTitles {
			m.Titles = append(m.Titles, t.Title)
		}
	}
	// Radarr's median movie length, for a movie without one.
	if m.Runtime <= 0 {
		m.Runtime = 110
	}
	if m.Library, err = db.ListMovieLibrary(ctx, s.Pool); err != nil {
		return m, query, err
	}
	if m.History, err = db.ListMovieHistory(ctx, s.Pool, movie.ID); err != nil {
		return m, query, err
	}
	if m.Blocklist, err = db.ListBlocklistedReleases(ctx, s.Pool, movie.ID); err != nil {
		return m, query, err
	}
	if movie.HasFile {
		m.File = &FileState{Quality: movie.FileQuality}
		files, err := db.ListMovieFiles(ctx, s.Pool, movie.ID)
		if err != nil {
			return m, query, err
		}
		if len(files) > 0 {
			m.File.Proper, m.File.Real = files[0].Proper, files[0].Real
		}
	}
	if s.Queued != nil {
		if g, ok := s.Queued(ctx, movie.ID); ok {
			m.Queued = &FileState{Quality: g.Quality, Proper: g.Data.Proper, Real: g.Data.Real}
		}
	}
	var stat syscall.Statfs_t
	if movie.RootFolder != "" && syscall.Statfs(movie.RootFolder, &stat) == nil {
		m.FreeSpace = int64(stat.Bavail) * int64(stat.Bsize)
	}
	return m, query, nil
}

// Decisions searches every enabled indexer for a movie and judges what is
// found, for both an automatic and an interactive search.
func (s MovieSearcher) Decisions(ctx context.Context, movie models.MovieLibraryEntry, userInvoked bool) ([]Decision, []IndexerFailure, error) {
	m, query, err := s.context(ctx, movie)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %q: %w", movie.Title, err)
	}
	m.UserInvoked = userInvoked
	list, err := db.ListIndexers(ctx, s.Pool)
	if err != nil {
		return nil, nil, fmt.Errorf("listing indexers: %w", err)
	}
	var candidates []Candidate
	failures := []IndexerFailure{}
	for _, ix := range list {
		if !ix.Enabled {
			continue
		}
		releases, err := s.Search(ctx, ix, query)
		if err != nil {
			// One indexer being down shouldn't fail the whole search.
			applog.Warnf("AutoSearch", "searching %s for %q: %v", ix.Name, movie.Title, err)
			failures = append(failures, IndexerFailure{IndexerName: ix.Name, Error: err.Error()})
			continue
		}
		minSeeders := db.DefaultMinimumSeeders
		if ix.MinimumSeeders != nil {
			minSeeders = *ix.MinimumSeeders
		}
		for _, r := range releases {
			candidates = append(candidates, Candidate{
				Release: r, IndexerID: ix.ID, IndexerName: ix.Name,
				Protocol: ix.Protocol, IndexerPriority: ix.Priority,
				MinimumSeeders: minSeeders,
			})
		}
	}
	return Decide(m, candidates), failures, nil
}

// Grab is the grab of a decision, from the given ReleaseSource.
func (d Decision) Grab(source string) models.ReleaseGrab {
	url := d.Release.MagnetURL
	if url == "" {
		url = d.Release.DownloadURL
	}
	data := models.HistoryData{
		GUID: d.Release.GUID, InfoURL: d.Release.InfoURL, Size: d.Release.Size,
		ReleaseSource: source, ReleaseGroup: d.ReleaseGroup, IndexerFlags: d.Release.IndexerFlags,
		LanguageIDs: d.LanguageIDs, Proper: d.Proper, Real: d.Real,
	}
	if !d.Release.PublishDate.IsZero() {
		published := d.Release.PublishDate
		data.PublishDate = &published
	}
	return models.ReleaseGrab{
		DownloadURL: url, Title: d.Release.Title, IndexerName: d.IndexerName,
		Quality: d.Quality, InfoHash: releaseHash(d.Release), Data: data,
	}
}

// SearchAndGrab searches for a movie and grabs the preferred approved
// release, returning how many were grabbed. A search the user started also
// runs for an unmonitored or not yet available movie, as Radarr's does.
func (s MovieSearcher) SearchAndGrab(ctx context.Context, movieID int, userInvoked bool) (int, error) {
	movie, err := db.GetMovieLibraryEntry(ctx, s.Pool, movieID)
	if err != nil {
		return 0, fmt.Errorf("autosearch: loading movie %d: %w", movieID, err)
	}
	source := models.ReleaseSourceUserInvokedSearch
	if !userInvoked {
		source = models.ReleaseSourceSearch
		wanted, err := wantedUnasked(movie)
		if err != nil || !wanted {
			return 0, err
		}
	}
	if movie.HasFile && !models.QualityKnown(movie.FileQuality) {
		applog.Infof("AutoSearch", "skipping %q: the quality of its file is unknown, so it is replaced only by hand", movie.Title)
		return 0, nil
	}
	decisions, _, err := s.Decisions(ctx, movie, userInvoked)
	if err != nil {
		return 0, fmt.Errorf("autosearch: %w", err)
	}
	for _, d := range decisions {
		if !d.Approved() {
			continue
		}
		if err := s.Grab(ctx, movieID, d.Grab(source)); err != nil {
			return 0, fmt.Errorf("autosearch: grabbing %q from %s: %w", d.Release.Title, d.IndexerName, err)
		}
		applog.Infof("AutoSearch", "grabbed %q from %s for %q: quality %s, %d seeders, %d leechers, indexer priority %d (won over %d other candidate(s))",
			d.Release.Title, d.IndexerName, movie.Title, d.Quality, deref(d.Release.Seeders), deref(d.Release.Leechers), d.IndexerPriority, len(decisions)-1)
		return 1, nil
	}
	applog.Infof("AutoSearch", "no approved release for %q (%d found)", movie.Title, len(decisions))
	return 0, nil
}

// wantedUnasked reports whether a search nobody asked for should look for
// the movie.
func wantedUnasked(movie models.MovieLibraryEntry) (bool, error) {
	// A movie with a file below its profile's cutoff is still worth
	// searching (#263).
	if !movie.Monitored || movie.HasFile && !movie.Profile.CutoffUnmet(movie.FileQuality) {
		applog.Infof("AutoSearch", "skipping %q: no longer wanted", movie.Title)
		return false, nil
	}
	if movie.MinimumAvailability == "announced" {
		return true, nil
	}
	details, err := tmdb.GetMovieDetails(movie.TmdbID)
	if err != nil {
		return false, fmt.Errorf("autosearch: release dates of %q: %w", movie.Title, err)
	}
	cinema := details.TheatricalDate
	if cinema == "" {
		cinema = details.ReleaseDate
	}
	if !isAvailable(movie.MinimumAvailability, releaseDates{InCinemas: cinema, Digital: details.DigitalDate, Physical: details.PhysicalDate}, time.Now()) {
		applog.Infof("AutoSearch", "skipping %q: not yet available", movie.Title)
		return false, nil
	}
	return true, nil
}
