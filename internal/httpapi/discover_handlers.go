package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/plexapi"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/Fouchger/Castrarium/internal/tvdb"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// animeKeywordID mirrors upstream's ANIME_KEYWORD_ID: TMDB's keyword id for
// "anime", used to pick the anime vs. tv metadata-provider setting.
const animeKeywordID = 210024

// metadataProvider reports whether a TV show's season/episode data should
// come from TVDB instead of TMDB, the Go equivalent of upstream's
// getTvMetadataProvider/getMetadataProvider (server/api/metadata.ts):
// anime (by TMDB keyword) uses the anime setting, everything else uses the
// tv setting.
func metadataProvider(ctx context.Context, pool *pgxpool.Pool, keywords []tmdb.Keyword) string {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return settingsapi.MetadataProviderTmdb
	}
	for _, k := range keywords {
		if k.ID == animeKeywordID {
			return settings.MetadataSettings.Anime
		}
	}
	return settings.MetadataSettings.Tv
}

// seriesNumbering is the source of a series' season and episode numbers: the library's own for a series in it, so that
// a request names the seasons the library has (#684), and otherwise the provider setting.
func (s *Server) seriesNumbering(ctx context.Context, tmdbID int, keywords []tmdb.Keyword) string {
	if series, err := db.GetSeriesLibraryEntryByTmdbID(ctx, s.DB, tmdbID); err == nil {
		return series.Numbering
	}
	return metadataProvider(ctx, s.DB, keywords)
}

// tvdbSeasons converts tvdb.Season (episode counts only) into tmdb.Season,
// replacing TMDB's own season list the way upstream's enrichTmdbShowWithTvdbData
// does (season name becomes the bare number, poster/overview are dropped).
func tvdbSeasons(seasons []tvdb.Season) []tmdb.Season {
	out := make([]tmdb.Season, 0, len(seasons))
	for _, s := range seasons {
		out = append(out, tmdb.Season{ID: s.ID, SeasonNumber: s.SeasonNumber, EpisodeCount: s.EpisodeCount})
	}
	return out
}

type discoverResponse struct {
	Page         int   `json:"page"`
	Results      []any `json:"results"`
	TotalPages   int   `json:"totalPages"`
	TotalResults int   `json:"totalResults"`
}

func pageParam(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	return page
}

// attachMediaInfo looks up media rows for a page of TMDB results and merges
// each one's `mediaInfo` in, mirroring Media.getRelatedMedia.
func (s *Server) attachMediaInfo(r *http.Request, mediaType string, page tmdb.PageResult) discoverResponse {
	ids := make([]int, 0, len(page.Results))
	for _, res := range page.Results {
		ids = append(ids, res.ID)
	}
	mt := mediaType // empty mt means mixed results (trending): split by each result's own mediaType below
	related := map[int]any{}
	if mt != "" {
		if m, err := db.GetRelatedMedia(r.Context(), s.DB, mt, ids); err == nil {
			for id, media := range m {
				related[id] = media
			}
		}
	} else {
		movieIDs, tvIDs := []int{}, []int{}
		for _, res := range page.Results {
			if res.MediaType == "tv" {
				tvIDs = append(tvIDs, res.ID)
			} else if res.MediaType == "movie" {
				movieIDs = append(movieIDs, res.ID)
			}
		}
		if mm, err := db.GetRelatedMedia(r.Context(), s.DB, "movie", movieIDs); err == nil {
			for id, media := range mm {
				related[id] = media
			}
		}
		if tm, err := db.GetRelatedMedia(r.Context(), s.DB, "tv", tvIDs); err == nil {
			for id, media := range tm {
				related[id] = media
			}
		}
	}

	results := make([]any, 0, len(page.Results))
	for _, res := range page.Results {
		item := map[string]any{
			"id": res.ID, "mediaType": res.MediaType, "title": res.Title, "name": res.Name,
			"originalTitle": res.OriginalTitle, "originalName": res.OriginalName,
			"releaseDate": res.ReleaseDate, "firstAirDate": res.FirstAirDate,
			"posterPath": res.PosterPath, "backdropPath": res.BackdropPath,
			"overview": res.Overview, "voteAverage": res.VoteAverage, "voteCount": res.VoteCount,
			"popularity": res.Popularity, "genreIds": res.GenreIDs, "originalLanguage": res.OriginalLanguage,
			"originCountry": res.OriginCountry, "adult": res.Adult, "video": res.Video,
		}
		if mi, ok := related[res.ID]; ok {
			item["mediaInfo"] = mi
		}
		results = append(results, item)
	}

	return discoverResponse{Page: page.Page, Results: results, TotalPages: page.TotalPages, TotalResults: page.TotalResults}
}

func (s *Server) handleDiscoverMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := tmdb.GetDiscoverMovies(tmdb.DiscoverOptions{
		Page: pageParam(r), SortBy: q.Get("sortBy"), Genre: q.Get("genre"), Studio: q.Get("studio"),
		DateGte: q.Get("primaryReleaseDateGte"), DateLte: q.Get("primaryReleaseDateLte"),
		Language: q.Get("language"), Keywords: q.Get("keywords"), ExcludeKeywords: q.Get("excludeKeywords"),
		WatchRegion: q.Get("watchRegion"), WatchProvide: q.Get("watchProviders"),
		WithRuntimeGte: q.Get("withRuntimeGte"), WithRuntimeLte: q.Get("withRuntimeLte"),
		VoteAverageGte: q.Get("voteAverageGte"), VoteAverageLte: q.Get("voteAverageLte"),
		VoteCountGte: q.Get("voteCountGte"), VoteCountLte: q.Get("voteCountLte"),
		Certification: q.Get("certification"), CertificationGte: q.Get("certificationGte"),
		CertificationLte: q.Get("certificationLte"), CertificationCountry: q.Get("certificationCountry"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve movies.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "movie", page))
}

func (s *Server) handleDiscoverTv(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := tmdb.GetDiscoverTv(tmdb.DiscoverOptions{
		Page: pageParam(r), SortBy: q.Get("sortBy"), Genre: q.Get("genre"), Network: q.Get("network"),
		DateGte: q.Get("firstAirDateGte"), DateLte: q.Get("firstAirDateLte"),
		Language: q.Get("language"), Keywords: q.Get("keywords"), ExcludeKeywords: q.Get("excludeKeywords"),
		WatchRegion: q.Get("watchRegion"), WatchProvide: q.Get("watchProviders"),
		WithRuntimeGte: q.Get("withRuntimeGte"), WithRuntimeLte: q.Get("withRuntimeLte"),
		VoteAverageGte: q.Get("voteAverageGte"), VoteAverageLte: q.Get("voteAverageLte"),
		VoteCountGte: q.Get("voteCountGte"), VoteCountLte: q.Get("voteCountLte"),
		Status: q.Get("status"),
		Certification: q.Get("certification"), CertificationGte: q.Get("certificationGte"),
		CertificationLte: q.Get("certificationLte"), CertificationCountry: q.Get("certificationCountry"),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve TV shows.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "tv", page))
}

// handleGenres implements GET /api/v1/genres/{movie,tv}, the genre list
// FilterSlideover's genre checkboxes are populated from.
func (s *Server) handleGenres(mediaType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var genres []tmdb.Genre
		var err error
		if mediaType == "tv" {
			genres, err = tmdb.GetTvGenres()
		} else {
			genres, err = tmdb.GetMovieGenres()
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve genres.")
			return
		}
		writeJSON(w, http.StatusOK, genres)
	}
}

// handleDiscoverMoviesByStudio implements GET /api/v1/discover/movies/studio/{studioId},
// a discover/movies page filtered to one studio, with the studio's name and
// logo attached for the page header.
func (s *Server) handleDiscoverMoviesByStudio(w http.ResponseWriter, r *http.Request) {
	studioID := chi.URLParam(r, "studioId")
	id, err := strconv.Atoi(studioID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid studio ID.")
		return
	}
	studio, err := tmdb.GetCompanyDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Studio not found.")
		return
	}
	page, err := tmdb.GetDiscoverMovies(tmdb.DiscoverOptions{Page: pageParam(r), Studio: studioID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve movies.")
		return
	}
	resp := s.attachMediaInfo(r, "movie", page)
	writeJSON(w, http.StatusOK, map[string]any{
		"page": resp.Page, "results": resp.Results, "totalPages": resp.TotalPages, "totalResults": resp.TotalResults,
		"studio": map[string]any{"id": studio.ID, "name": studio.Name, "logoPath": studio.LogoPath},
	})
}

// handleDiscoverTvByNetwork implements GET /api/v1/discover/tv/network/{networkId},
// the network equivalent of handleDiscoverMoviesByStudio.
func (s *Server) handleDiscoverTvByNetwork(w http.ResponseWriter, r *http.Request) {
	networkID := chi.URLParam(r, "networkId")
	id, err := strconv.Atoi(networkID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid network ID.")
		return
	}
	network, err := tmdb.GetNetworkDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Network not found.")
		return
	}
	page, err := tmdb.GetDiscoverTv(tmdb.DiscoverOptions{Page: pageParam(r), Network: networkID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve TV shows.")
		return
	}
	resp := s.attachMediaInfo(r, "tv", page)
	writeJSON(w, http.StatusOK, map[string]any{
		"page": resp.Page, "results": resp.Results, "totalPages": resp.TotalPages, "totalResults": resp.TotalResults,
		"network": map[string]any{"id": network.ID, "name": network.Name, "logoPath": network.LogoPath},
	})
}

func (s *Server) handleDiscoverTrending(w http.ResponseWriter, r *http.Request) {
	page, err := tmdb.GetTrending(pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve trending titles.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "", page))
}

// handleWatchlist implements GET /api/v1/discover/watchlist: the user's
// Plex Universal Watchlist, resolved to TMDB IDs. Mirrors upstream's
// discoverRoutes.get('/watchlist') without its non-Plex-user local-watchlist
// fallback (this rewrite has no local Watchlist entity/table yet).
func (s *Server) handleWatchlist(w http.ResponseWriter, r *http.Request) {
	const itemsPerPage = 20
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}
	offset := (page - 1) * itemsPerPage

	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{},
		})
		return
	}

	if user.PlexToken == "" {
		// Non-Plex users have no Plex Universal Watchlist to sync, so this
		// slider falls back to their local watchlist_item table, mirroring
		// the local-watchlist branch upstream's discoverRoutes.get('/watchlist')
		// takes for the same case.
		items, total, err := db.ListWatchlistItems(r.Context(), s.DB, user.ID, offset, itemsPerPage)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve watchlist.")
			return
		}
		results := make([]any, 0, len(items))
		for _, item := range items {
			results = append(results, map[string]any{
				"id": item.TmdbID, "title": item.Title,
				"mediaType": item.MediaType, "tmdbId": item.TmdbID,
			})
		}
		totalPages := 1
		if itemsPerPage > 0 {
			totalPages = (total + itemsPerPage - 1) / itemsPerPage
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"page": page, "totalPages": totalPages, "totalResults": total, "results": results,
		})
		return
	}

	items, total, err := plexapi.NewClient(user.PlexToken).GetWatchlist(offset, itemsPerPage)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve watchlist.")
		return
	}

	results := make([]any, 0, len(items))
	for _, item := range items {
		mediaType := "movie"
		if item.Type == "show" {
			mediaType = "tv"
		}
		results = append(results, map[string]any{
			"id": item.TmdbID, "ratingKey": item.RatingKey, "title": item.Title,
			"mediaType": mediaType, "tmdbId": item.TmdbID,
		})
	}

	totalPages := 1
	if itemsPerPage > 0 {
		totalPages = (total + itemsPerPage - 1) / itemsPerPage
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"page": page, "totalPages": totalPages, "totalResults": total, "results": results,
	})
}

// handleSearch implements GET /api/v1/search.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("query")
	if query == "" {
		writeJSON(w, http.StatusOK, discoverResponse{Page: 1, Results: []any{}})
		return
	}
	page, err := tmdb.Search(query, pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve search results.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "", page))
}

// handleMovieDetails implements a trimmed GET /api/v1/movie/{id}: enough
// for the Request modal and (later) a movie detail page.
func (s *Server) handleMovieDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid movie ID.")
		return
	}
	details, err := tmdb.GetMovieDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "Movie not found.")
		return
	}
	resp := map[string]any{
		"id": details.ID, "title": details.Title, "overview": details.Overview,
		"tagline": details.Tagline, "status": details.Status,
		"posterPath": details.PosterPath, "backdropPath": details.BackdropPath,
		"releaseDate": details.ReleaseDate, "runtime": details.Runtime, "voteAverage": details.VoteAverage,
		"budget": details.Budget, "revenue": details.Revenue, "originalLanguage": details.OriginalLanguage,
		"productionCountries": details.ProductionCountries,
		"mediaType":           "movie", "genres": details.Genres, "productionCompanies": details.ProductionCompanies,
		"credits":        map[string]any{"cast": details.Cast, "crew": details.Crew},
		"keywords":       details.Keywords,
		"collection":     details.Collection,
		"certification":  details.Certification,
		"trailerKey":     details.TrailerKey,
		"watchProviders": details.WatchProviders,
		"imdbId":         details.ImdbID,
	}
	if m, err := db.GetMediaByTmdb(r.Context(), s.DB, "movie", id); err == nil {
		resp["mediaInfo"] = m
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		if onWatchlist, err := db.IsOnWatchlist(r.Context(), s.DB, user.ID, id, "movie"); err == nil {
			resp["onUserWatchlist"] = onWatchlist
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMovieRecommendations(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid movie ID.")
		return
	}
	page, err := tmdb.GetMovieRecommendations(id, pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve recommendations.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "movie", page))
}

func (s *Server) handleMovieSimilar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid movie ID.")
		return
	}
	page, err := tmdb.GetMovieSimilar(id, pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve similar movies.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "movie", page))
}

// handleTvDetails implements a trimmed GET /api/v1/tv/{id}.
func (s *Server) handleTvDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid TV show ID.")
		return
	}
	details, err := tmdb.GetTvDetails(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "TV show not found.")
		return
	}
	// Set only when TheTVDB's data is in the response: the UI then has to
	// attribute it.
	metadataSource := ""
	if s.seriesNumbering(r.Context(), id, details.Keywords) == settingsapi.MetadataProviderTvdb && details.TvdbID != 0 {
		if seasons, err := tvdb.GetSeasons(details.TvdbID); err == nil && len(seasons) > 0 {
			details.Seasons = tvdbSeasons(seasons)
			metadataSource = settingsapi.MetadataProviderTvdb
		}
	}
	resp := map[string]any{
		"id": details.ID, "name": details.Name, "overview": details.Overview,
		"tagline": details.Tagline, "status": details.Status,
		"posterPath": details.PosterPath, "backdropPath": details.BackdropPath,
		"firstAirDate": details.FirstAirDate, "voteAverage": details.VoteAverage, "seasons": details.Seasons,
		"originalLanguage": details.OriginalLanguage, "productionCountries": details.ProductionCountries,
		"mediaType":           "tv", "genres": details.Genres, "productionCompanies": details.ProductionCompanies,
		"networks":       details.Networks,
		"credits":        map[string]any{"cast": details.Cast, "crew": details.Crew},
		"keywords":       details.Keywords,
		"certification":  details.Certification,
		"trailerKey":     details.TrailerKey,
		"watchProviders": details.WatchProviders,
		"imdbId":         details.ImdbID,
		"tvdbId":         details.TvdbID,
		"nextAirDate":    details.NextAirDate,
	}
	if metadataSource != "" {
		resp["metadataSource"] = metadataSource
	}
	if m, err := db.GetMediaByTmdb(r.Context(), s.DB, "tv", id); err == nil {
		resp["mediaInfo"] = m
	}
	if user, ok := auth.UserFromContext(r.Context()); ok {
		if onWatchlist, err := db.IsOnWatchlist(r.Context(), s.DB, user.ID, id, "tv"); err == nil {
			resp["onUserWatchlist"] = onWatchlist
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleTvSeasonDetails implements GET /api/v1/tv/{id}/season/{seasonNumber}.
func (s *Server) handleTvSeasonDetails(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid TV show ID.")
		return
	}
	seasonNumber, err := strconv.Atoi(chi.URLParam(r, "seasonNumber"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid season number.")
		return
	}
	if details, dErr := tmdb.GetTvDetails(id); dErr == nil &&
		s.seriesNumbering(r.Context(), id, details.Keywords) == settingsapi.MetadataProviderTvdb &&
		details.TvdbID != 0 {
		if episodes, tErr := tvdb.GetSeasonEpisodes(details.TvdbID, seasonNumber); tErr == nil && len(episodes) > 0 {
			out := tmdb.SeasonWithEpisodes{ID: details.TvdbID, MetadataSource: settingsapi.MetadataProviderTvdb}
			for _, e := range episodes {
				out.Episodes = append(out.Episodes, tmdb.Episode{
					ID: e.ID, EpisodeNumber: e.EpisodeNumber, Name: e.Name,
					Overview: e.Overview, AirDate: e.AirDate, StillPath: e.StillPath,
				})
			}
			writeJSON(w, http.StatusOK, out)
			return
		}
	}

	season, err := tmdb.GetTvSeasonDetails(id, seasonNumber)
	if err != nil {
		writeError(w, http.StatusNotFound, "Season not found.")
		return
	}
	writeJSON(w, http.StatusOK, season)
}

func (s *Server) handleTvRecommendations(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid TV show ID.")
		return
	}
	page, err := tmdb.GetTvRecommendations(id, pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve recommendations.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "tv", page))
}

func (s *Server) handleTvSimilar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid TV show ID.")
		return
	}
	page, err := tmdb.GetTvSimilar(id, pageParam(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve similar TV shows.")
		return
	}
	writeJSON(w, http.StatusOK, s.attachMediaInfo(r, "tv", page))
}

func (s *Server) handleGenreSlider(mediaType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := tmdb.GetGenreSlider(mediaType)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to retrieve genre slider.")
			return
		}
		writeJSON(w, http.StatusOK, items)
	}
}
