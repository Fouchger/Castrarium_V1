// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts (HTTP surface shape adapted, not transliterated -- only the routes
// internal/discover actually implements are exposed here; see that package's doc comment for
// what's out of scope), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed
// under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/discover"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// DiscoverHandler exposes #45's browse surface over HTTP.
type DiscoverHandler struct {
	Discover *discover.Service
}

func queryInt(r *http.Request, key string, fallback int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// Movies handles GET /discover/movies.
func (h *DiscoverHandler) Movies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := h.Discover.DiscoverMovies(r.Context(), metadata.DiscoverMoviesOptions{
		Page: queryInt(r, "page", 1), Language: q.Get("language"), Genre: q.Get("genre"),
		Company:               queryInt(r, "company", 0),
		Keyword:               queryInt(r, "keyword", 0),
		PrimaryReleaseDateGte: q.Get("primaryReleaseDateGte"), PrimaryReleaseDateLte: q.Get("primaryReleaseDateLte"),
		SortBy: q.Get("sortBy"),
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// TV handles GET /discover/tv.
func (h *DiscoverHandler) TV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := h.Discover.DiscoverTV(r.Context(), metadata.DiscoverTVOptions{
		Page: queryInt(r, "page", 1), Language: q.Get("language"), Genre: q.Get("genre"),
		Network: queryInt(r, "network", 0), Keyword: queryInt(r, "keyword", 0), FirstAirDateGte: q.Get("firstAirDateGte"),
		FirstAirDateLte: q.Get("firstAirDateLte"), SortBy: q.Get("sortBy"),
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// Backdrops handles GET /backdrops -- public and unauthenticated (shown on the login page,
// before any session exists, per #310). Original Castrarium work, not a port: no code copied
// from Seerr's own backdrops route, only the general idea of a rotating-backdrop login
// background. Unlike upstream's cached/random selection from the user's own library, this is a
// live, on-demand call against TMDB's own trending-this-week results -- the same
// "no local cache/background job" posture internal/discover's RecentlyAdded and
// internal/watchlist already use elsewhere in this codebase, not upstream's heavier approach.
func (h *DiscoverHandler) Backdrops(w http.ResponseWriter, r *http.Request) {
	resp, err := h.Discover.Trending(r.Context(), "all", "week", 1, "")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	backdrops := make([]string, 0, len(resp.Results))
	for _, result := range resp.Results {
		if result.BackdropPath != "" {
			backdrops = append(backdrops, result.BackdropPath)
		}
	}
	writeJSON(w, http.StatusOK, map[string][]string{"backdrops": backdrops})
}

// Trending handles GET /discover/trending.
func (h *DiscoverHandler) Trending(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mediaType := q.Get("mediaType")
	if mediaType == "" {
		mediaType = "all"
	}
	timeWindow := q.Get("timeWindow")
	if timeWindow == "" {
		timeWindow = "day"
	}

	resp, err := h.Discover.Trending(r.Context(), mediaType, timeWindow, queryInt(r, "page", 1), q.Get("language"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// UpcomingMovies handles GET /discover/movies/upcoming.
func (h *DiscoverHandler) UpcomingMovies(w http.ResponseWriter, r *http.Request) {
	today := time.Now().UTC().Format("2006-01-02")
	resp, err := h.Discover.UpcomingMovies(r.Context(), queryInt(r, "page", 1), r.URL.Query().Get("language"), today)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// UpcomingTV handles GET /discover/tv/upcoming.
func (h *DiscoverHandler) UpcomingTV(w http.ResponseWriter, r *http.Request) {
	today := time.Now().UTC().Format("2006-01-02")
	resp, err := h.Discover.UpcomingTV(r.Context(), queryInt(r, "page", 1), r.URL.Query().Get("language"), today)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// RecentlyAdded handles GET /discover/recently-added (#123). lookbackHours defaults to 72 --
// generous enough that a Discover page visited a day or two apart still shows something, without
// querying a Plex server's entire library history on every request.
func (h *DiscoverHandler) RecentlyAdded(w http.ResponseWriter, r *http.Request) {
	lookback := time.Duration(queryInt(r, "lookbackHours", 72)) * time.Hour
	resp, err := h.Discover.RecentlyAdded(r.Context(), lookback)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// MovieGenres handles GET /discover/genres/movie.
func (h *DiscoverHandler) MovieGenres(w http.ResponseWriter, r *http.Request) {
	genres, err := h.Discover.MovieGenres(r.Context(), r.URL.Query().Get("language"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, genres)
}

// TVGenres handles GET /discover/genres/tv.
func (h *DiscoverHandler) TVGenres(w http.ResponseWriter, r *http.Request) {
	genres, err := h.Discover.TVGenres(r.Context(), r.URL.Query().Get("language"))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, genres)
}
