// Original Castrarium work -- not a port. #19's GetMovie fetches minimal fields for the tmdb:
// search provider; this adds the full detail page #46 needs (genres, runtime, cast/crew,
// videos, imdb id) via a second, richer endpoint call rather than changing GetMovie's existing
// contract.
package metadata

import (
	"context"
	"fmt"
	"net/url"
)

// MovieDetail is a movie's full TMDB detail page.
type MovieDetail struct {
	TMDBID       int          `json:"tmdbId"`
	IMDBID       string       `json:"imdbId,omitempty"`
	Title        string       `json:"title"`
	Overview     string       `json:"overview,omitempty"`
	PosterPath   string       `json:"posterPath,omitempty"`
	BackdropPath string       `json:"backdropPath,omitempty"`
	ReleaseDate  string       `json:"releaseDate,omitempty"`
	Runtime      int          `json:"runtime,omitempty"`
	VoteAverage  float64      `json:"voteAverage,omitempty"`
	Genres       []Genre      `json:"genres"`
	Cast         []CastMember `json:"cast"`
	Crew         []CrewMember `json:"crew"`
	Videos       []Video      `json:"videos"`
	// TMDBStatus/Budget/Revenue/OriginalLanguage/ProductionCountries/ProductionCompanies (#124's
	// info sidebar) are all plain top-level fields TMDB's base /movie/{id} response already
	// includes -- no extra append_to_response needed, unlike Recommendations below. Named
	// TMDBStatus, not Status: MovieDetailResponse (internal/media/service.go) already has its
	// own Status *db.MediaStatus field (Castrarium's own availability status) with the same
	// json:"status" tag -- a same-name collision on an embedded field would have Go's own
	// encoding/json silently drop this one (the shallower, explicitly-declared field wins),
	// never reaching the frontend at all.
	TMDBStatus          string         `json:"tmdbStatus,omitempty"`
	Budget              int64          `json:"budget,omitempty"`
	Revenue             int64          `json:"revenue,omitempty"`
	OriginalLanguage    string         `json:"originalLanguage,omitempty"`
	ProductionCountries []string       `json:"productionCountries"`
	ProductionCompanies []string       `json:"productionCompanies"`
	Recommendations     []SearchResult `json:"recommendations"`
	// Keywords (#124): clickable tag pills, each linking to /movies?keyword={id} (BrowsePage,
	// internal/metadata/discover.go's new Keyword filter) -- the same Genre{ID, Name} shape,
	// not a new type, since TMDB's keyword objects are id+name too.
	Keywords []Genre `json:"keywords"`
	// WatchProviders (#124's "Currently Streaming On" row) is already resolved to the region
	// GetMovieDetails was called with -- see watch_providers.go's own doc comment.
	WatchProviders *WatchProviders `json:"watchProviders,omitempty"`
}

type movieDetailRaw struct {
	ID                  int     `json:"id"`
	IMDBID              string  `json:"imdb_id"`
	Title               string  `json:"title"`
	Overview            string  `json:"overview"`
	PosterPath          string  `json:"poster_path"`
	BackdropPath        string  `json:"backdrop_path"`
	ReleaseDate         string  `json:"release_date"`
	Runtime             int     `json:"runtime"`
	VoteAverage         float64 `json:"vote_average"`
	Genres              []Genre `json:"genres"`
	Status              string  `json:"status"`
	Budget              int64   `json:"budget"`
	Revenue             int64   `json:"revenue"`
	OriginalLanguage    string  `json:"original_language"`
	ProductionCountries []struct {
		Name string `json:"name"`
	} `json:"production_countries"`
	ProductionCompanies []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	Credits         creditsRaw    `json:"credits"`
	Videos          videosRaw     `json:"videos"`
	Recommendations tmdbSearchRaw `json:"recommendations"`
	// A movie's own keywords come back nested one level deeper than TV's do (see tv_detail.go's
	// own raw struct) -- {"keywords": {"keywords": [...]}}, not {"keywords": {"results": [...]}}.
	// A real TMDB API asymmetry, verified against its own API reference docs this session, not
	// a guess.
	Keywords struct {
		Keywords []Genre `json:"keywords"`
	} `json:"keywords"`
	WatchProviders watchProvidersRaw `json:"watch/providers"`
}

// GetMovieDetails fetches a movie's full detail page. region (an ISO 3166-1 country code, e.g.
// "US") resolves WatchProviders to that one region -- pass "" to skip watch-provider data
// entirely (region is required by TMDB's own semantics: there's no sensible "every region"
// single value to return instead).
// GET /movie/{id}?append_to_response=credits,videos,recommendations,keywords,watch/providers.
func (c *TMDBClient) GetMovieDetails(ctx context.Context, id int, language, region string) (*MovieDetail, error) {
	params := url.Values{"append_to_response": {"credits,videos,recommendations,keywords,watch/providers"}}
	if language != "" {
		params.Set("language", language)
	}

	var raw movieDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/movie/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb movie %d details: %w", id, err)
	}

	countries := make([]string, len(raw.ProductionCountries))
	for i, pc := range raw.ProductionCountries {
		countries[i] = pc.Name
	}
	companies := make([]string, len(raw.ProductionCompanies))
	for i, pc := range raw.ProductionCompanies {
		companies[i] = pc.Name
	}

	return &MovieDetail{
		TMDBID: raw.ID, IMDBID: raw.IMDBID, Title: raw.Title, Overview: raw.Overview,
		PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath, ReleaseDate: raw.ReleaseDate,
		Runtime: raw.Runtime, VoteAverage: raw.VoteAverage, Genres: raw.Genres,
		Cast: raw.Credits.toCast(), Crew: raw.Credits.toCrew(), Videos: raw.Videos.toVideos(),
		TMDBStatus: raw.Status, Budget: raw.Budget, Revenue: raw.Revenue, OriginalLanguage: raw.OriginalLanguage,
		ProductionCountries: countries, ProductionCompanies: companies,
		Recommendations: raw.Recommendations.toResponse(MediaTypeMovie).Results,
		Keywords:        raw.Keywords.Keywords,
		WatchProviders:  raw.WatchProviders.resolve(region),
	}, nil
}
