// Radarr's Search Movie, Interactive Search and Mark as Failed.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/Radarr.Api.V3/Indexers/ReleaseController.cs, History/HistoryController.cs,
// src/NzbDrone.Core/IndexerSearch/MoviesSearchService.cs,
// Download/FailedDownloadService.cs and RedownloadFailedDownloadService.cs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/autosearch"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SearchMovieIndexer searches one indexer for a movie, by id where it can,
// and records the query in the indexer's history.
func SearchMovieIndexer(pool *pgxpool.Pool) autosearch.MovieSearchFunc {
	return func(ctx context.Context, ix db.Indexer, q indexers.MovieQuery) ([]indexers.Release, error) {
		start := time.Now()
		var releases []indexers.Release
		var err error
		if ix.Implementation == models.IndexerImplementationCardigann {
			// Cardigann definitions are searched by keywords, same as
			// before #350 -- but now with the movie's own imdbid forwarded
			// too (indexers.SearchParams, cardigann.Query's `.IMDBID`),
			// for the rare definition whose search.inputs wants to filter
			// or branch on it; most don't and are unaffected.
			releases, err = SearchIndexer(ctx, pool, ix, q.Text(), nil, indexers.SearchParams{Mode: "movie", IMDBID: q.ImdbID})
		} else {
			releases, err = searchTorznabMovie(ctx, pool, ix, q)
		}
		entry := db.IndexerHistoryEntry{
			IndexerID: ix.ID, EventType: models.IndexerHistoryEventQuery, Source: models.IndexerSourceSearch,
			Query: q.Text(), Success: err == nil, ElapsedMs: int(time.Since(start).Milliseconds()), Results: len(releases),
		}
		if err != nil {
			entry.ErrorMessage = err.Error()
		}
		_ = db.RecordIndexerHistory(ctx, pool, entry)
		return releases, err
	}
}

// searchTorznabMovie is indexers.SearchMovie through the indexer's proxy.
func searchTorznabMovie(ctx context.Context, pool *pgxpool.Pool, ix db.Indexer, q indexers.MovieQuery) (releases []indexers.Release, err error) {
	// The error can quote the indexer key.
	defer func() { err = redact.Error(err) }()
	proxy, err := resolveIndexerProxy(ctx, pool, ix)
	if err != nil {
		return nil, err
	}
	return indexers.SearchMovie(ctx, indexers.Target{
		BaseURL: ix.BaseURL, APIPath: ix.APIPath, APIKey: ix.APIKey, Categories: ix.Categories, Proxy: proxy,
	}, q)
}

// QueuedMovieGrab returns a movie's grab that qbittorrent is still
// downloading.
func QueuedMovieGrab(pool *pgxpool.Pool) autosearch.QueuedFunc {
	return func(ctx context.Context, movieID int) (models.DownloadHistoryEntry, bool) {
		latest, err := db.FindLatestGrab(ctx, pool, movieID)
		if err != nil || latest.EventType != models.DownloadEventGrabbed {
			return latest, false
		}
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		client, err := qbittorrentClient(ctx)
		if err != nil {
			return latest, false
		}
		torrents, err := client.ListTorrents(ctx, radarrDownloadCategory)
		return latest, err == nil && torrentStillActive(torrents, latest.TorrentHash, latest.SourceTitle)
	}
}

func (s *Server) movieSearcher() autosearch.MovieSearcher {
	return autosearch.MovieSearcher{
		Pool: s.DB, Search: SearchMovieIndexer(s.DB), Queued: QueuedMovieGrab(s.DB),
		Grab: func(ctx context.Context, movieID int, grab models.ReleaseGrab) error {
			return GrabMovieRelease(ctx, s.DB, movieID, grab)
		},
	}
}

// searchMovies is Radarr's MoviesSearch command: it grabs the preferred
// approved release of each movie and reports how many were grabbed.
func (s *Server) searchMovies(library []models.MovieLibraryEntry, userInvoked bool) int {
	ids := make([]int, len(library))
	for i, m := range library {
		ids[i] = m.ID
	}
	return runMovieCommand("MoviesSearch", ids, func(ctx context.Context, progress func(string)) (string, error) {
		searcher := s.movieSearcher()
		progress(fmt.Sprintf("Performing search for %d movies", len(library)))
		downloaded := 0
		var failed error
		for _, movie := range library {
			n, err := searcher.SearchAndGrab(ctx, movie.ID, userInvoked)
			downloaded += n
			if err != nil {
				applog.Warnf("Movies", "searching for %q: %v", movie.Title, err)
				failed = errors.Join(failed, fmt.Errorf("Unable to search for %s: %w.", movie.Title, err))
			}
		}
		return fmt.Sprintf("Completed search for %d movies. %d reports downloaded.", len(library), downloaded), failed
	})
}

// releaseKept is how long a release found by an interactive search can be
// grabbed, as in Radarr.
const releaseKept = 30 * time.Minute

type foundRelease struct {
	decision autosearch.Decision
	found    time.Time
}

var foundReleases = struct {
	sync.Mutex
	byKey map[string]foundRelease
}{byKey: map[string]foundRelease{}}

func releaseKey(movieID, indexerID int, guid string) string {
	return fmt.Sprintf("%d_%d_%s", movieID, indexerID, guid)
}

type releaseHistory struct {
	Grabbed time.Time  `json:"grabbed"`
	Failed  *time.Time `json:"failed,omitempty"`
}

// releaseResource is Radarr's ReleaseResource.
type releaseResource struct {
	GUID            string            `json:"guid"`
	IndexerID       int               `json:"indexerId"`
	Indexer         string            `json:"indexer"`
	Protocol        string            `json:"protocol"`
	Title           string            `json:"title"`
	InfoURL         string            `json:"infoUrl,omitempty"`
	PublishDate     *time.Time        `json:"publishDate,omitempty"`
	AgeMinutes      *int              `json:"ageMinutes,omitempty"`
	Size            int64             `json:"size"`
	Seeders         *int              `json:"seeders,omitempty"`
	Leechers        *int              `json:"leechers,omitempty"`
	Quality         string            `json:"quality"`
	Proper          bool              `json:"proper"`
	Real            bool              `json:"real"`
	QualityWeight   int               `json:"qualityWeight"`
	Languages       []models.Language `json:"languages"`
	IndexerFlags    []string          `json:"indexerFlags"`
	Rejections      []string          `json:"rejections"`
	DownloadAllowed bool              `json:"downloadAllowed"`
	ReleaseWeight   int               `json:"releaseWeight"`
	History         *releaseHistory   `json:"history,omitempty"`
}

func flagNames(flags int) []string {
	out := []string{}
	for _, f := range models.IndexerFlags {
		if flags&f.ID != 0 {
			out = append(out, f.Name)
		}
	}
	return out
}

// grabHistoryOf is when this release was last grabbed, and whether that
// failed. history is newest first.
func grabHistoryOf(history []models.DownloadHistoryEntry, d autosearch.Decision) *releaseHistory {
	hash := strings.ToLower(d.Release.InfoHash)
	i := slices.IndexFunc(history, func(h models.DownloadHistoryEntry) bool {
		if h.EventType != models.DownloadEventGrabbed {
			return false
		}
		return d.Release.GUID != "" && h.Data.GUID == d.Release.GUID ||
			d.Release.InfoURL != "" && h.Data.InfoURL == d.Release.InfoURL ||
			hash != "" && strings.EqualFold(h.TorrentHash, hash) ||
			h.SourceTitle == d.Release.Title && h.IndexerName == d.IndexerName
	})
	if i < 0 {
		return nil
	}
	grabbed := history[i]
	out := &releaseHistory{Grabbed: grabbed.CreatedAt}
	for _, h := range history[:i] {
		if h.EventType == models.DownloadEventFailed && h.SourceTitle == grabbed.SourceTitle && h.TorrentHash == grabbed.TorrentHash {
			failed := h.CreatedAt
			out.Failed = &failed
		}
	}
	return out
}

func releaseResourceOf(movieID, weight int, profile models.QualityProfile, d autosearch.Decision) releaseResource {
	guid := d.Release.GUID
	if guid == "" {
		guid = d.Release.DownloadURL
	}
	revision := 0
	if d.Proper {
		revision = 1
	}
	out := releaseResource{
		GUID: guid, IndexerID: d.IndexerID, Indexer: d.IndexerName, Protocol: d.Protocol,
		Title: d.Release.Title, InfoURL: d.Release.InfoURL, Size: d.Release.Size,
		Seeders: d.Release.Seeders, Leechers: d.Release.Leechers,
		Quality: d.Quality, Proper: d.Proper, Real: d.Real,
		QualityWeight: profile.Rank(d.Quality)*100 + revision,
		Languages:     models.LanguagesByID(d.LanguageIDs), IndexerFlags: flagNames(d.Release.IndexerFlags),
		Rejections: append([]string{}, d.Rejections...), DownloadAllowed: d.MovieMatched, ReleaseWeight: weight,
	}
	if !d.Release.PublishDate.IsZero() {
		published, age := d.Release.PublishDate, max(int(time.Since(d.Release.PublishDate).Minutes()), 0)
		out.PublishDate, out.AgeMinutes = &published, &age
	}
	foundReleases.Lock()
	defer foundReleases.Unlock()
	for key, r := range foundReleases.byKey {
		if time.Since(r.found) > releaseKept {
			delete(foundReleases.byKey, key)
		}
	}
	foundReleases.byKey[releaseKey(movieID, d.IndexerID, guid)] = foundRelease{d, time.Now()}
	return out
}

// handleSearchMovieReleases implements GET /api/v1/movies/{id}/releases,
// Radarr's Interactive Search.
func (s *Server) handleSearchMovieReleases(w http.ResponseWriter, r *http.Request) {
	movie, ok := s.movieForFiles(w, r)
	if !ok {
		return
	}
	decisions, failures, err := s.movieSearcher().Decisions(r.Context(), movie, true)
	if err == nil {
		var history []models.DownloadHistoryEntry
		if history, err = db.ListMovieHistory(r.Context(), s.DB, movie.ID); err == nil {
			releases := make([]releaseResource, len(decisions))
			for i, d := range decisions {
				releases[i] = releaseResourceOf(movie.ID, i, movie.Profile, d)
				releases[i].History = grabHistoryOf(history, d)
			}
			writeJSON(w, http.StatusOK, map[string]any{"releases": releases, "errors": failures})
			return
		}
	}
	applog.Warnf("Movies", "searching releases of %q: %v", movie.Title, err)
	writeError(w, http.StatusInternalServerError, "Unable to search the indexers.")
}

// releaseOverride is what Radarr's "Override and Grab" replaces.
type releaseOverride struct {
	MovieID   int    `json:"movieId"`
	Quality   string `json:"quality"`
	Proper    bool   `json:"proper"`
	Real      bool   `json:"real"`
	Languages []int  `json:"languages"`
}

func (o releaseOverride) problem() string {
	switch {
	case o.MovieID == 0:
		return "Movie must be selected"
	case !slices.Contains(models.QualityLadder, o.Quality):
		return "Quality must be selected"
	case len(o.Languages) == 0 || slices.ContainsFunc(o.Languages, func(id int) bool { return !models.ValidLanguageID(id) }):
		return "At least one language must be selected"
	}
	return ""
}

// handleGrabFoundRelease implements POST /api/v1/movies/{id}/releases:
// grabbing a release an interactive search of the movie found.
func (s *Server) handleGrabFoundRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body struct {
		GUID      string           `json:"guid"`
		IndexerID int              `json:"indexerId"`
		Override  *releaseOverride `json:"override"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.GUID == "" {
		writeError(w, http.StatusBadRequest, "guid and indexerId are required.")
		return
	}
	foundReleases.Lock()
	found, ok := foundReleases.byKey[releaseKey(id, body.IndexerID, body.GUID)]
	foundReleases.Unlock()
	if !ok || time.Since(found.found) > releaseKept {
		writeError(w, http.StatusNotFound, "Couldn't find requested release in cache, try searching again")
		return
	}
	d := found.decision
	if o := body.Override; o != nil {
		if problem := o.problem(); problem != "" {
			writeError(w, http.StatusBadRequest, problem)
			return
		}
		id = o.MovieID
		d.Quality, d.Proper, d.Real, d.LanguageIDs = o.Quality, o.Proper, o.Real, o.Languages
	}
	err = GrabMovieRelease(r.Context(), s.DB, id, d.Grab(models.ReleaseSourceInteractiveSearch))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrMovieNotFound):
		writeError(w, http.StatusNotFound, "Movie not found in the library.")
	case errors.Is(err, ErrDuplicateGrab):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrVPNTunnelDown), errors.Is(err, ErrQbittorrentUnreachable):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		applog.Warnf("Movies", "grabbing %q: %v", d.Release.Title, err)
		writeError(w, http.StatusInternalServerError, "Grabbed, but failed to record history.")
	}
}

// markAsFailed blocklists a grabbed release and records the failure.
func markAsFailed(ctx context.Context, pool *pgxpool.Pool, grabbed models.DownloadHistoryEntry) error {
	const message = "Manually marked as failed"
	if err := db.AddBlocklistedRelease(ctx, pool, models.BlocklistedRelease{
		MovieID: grabbed.MovieID, SourceTitle: grabbed.SourceTitle, TorrentHash: grabbed.TorrentHash,
		IndexerName: grabbed.IndexerName, Message: message,
	}); err != nil {
		return err
	}
	data := grabbed.Data
	data.Message = message
	return db.AddMovieHistory(ctx, pool, grabbed.MovieID, models.DownloadEventFailed, grabbed.SourceTitle,
		grabbed.Quality, grabbed.TorrentHash, grabbed.IndexerName, data)
}

// handleMarkHistoryFailed implements POST /api/v1/history/failed/{id},
// Radarr's Mark as Failed: blocklist the release and search for another.
func (s *Server) handleMarkHistoryFailed(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	entry, err := db.GetHistoryEntry(r.Context(), s.DB, id)
	if err != nil || entry.MovieID == 0 || entry.EventType != models.DownloadEventGrabbed {
		writeError(w, http.StatusNotFound, "Grabbed history item not found.")
		return
	}
	movie, err := db.GetMovieLibraryEntry(r.Context(), s.DB, entry.MovieID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	if err := markAsFailed(r.Context(), s.DB, entry); err != nil {
		applog.Warnf("Movies", "marking history %d as failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Unable to mark as failed.")
		return
	}
	s.searchMovies([]models.MovieLibraryEntry{movie}, false)
	writeJSON(w, http.StatusOK, struct{}{})
}
