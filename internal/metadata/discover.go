// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/discover.ts (directory listing + full file read this session; only the
// core browse surface is ported, see this file's own modification notes below), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only genre, primary-release-date-range, and page filters are ported for
// discover/movies and discover/tv -- upstream's much larger filter surface (certification,
// watch providers/region, runtime, vote average/count, keywords, studio/network lookup by id)
// is out of scope for #45 and not silently dropped; it's a real gap, trackable as a follow-up
// once there's a UI that would actually expose those filters. Collection detail, person detail
// + credits, and configurable discover sliders (upstream's DiscoverSlider entity) are also out
// of scope for #45 -- collection/person detail naturally belongs with #46 (Media detail pages),
// and discover sliders need a UI to be worth building (none exists yet).
package metadata

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Genre is one TMDB genre (movie or TV).
type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type tmdbGenreListRaw struct {
	Genres []Genre `json:"genres"`
}

// GetMovieGenres lists TMDB's movie genres. GET /genre/movie/list.
func (c *TMDBClient) GetMovieGenres(ctx context.Context, language string) ([]Genre, error) {
	params := url.Values{}
	if language != "" {
		params.Set("language", language)
	}
	var raw tmdbGenreListRaw
	if err := c.get(ctx, "/genre/movie/list", params, &raw); err != nil {
		return nil, fmt.Errorf("getting tmdb movie genres: %w", err)
	}
	return raw.Genres, nil
}

// GetTVGenres lists TMDB's TV genres. GET /genre/tv/list.
func (c *TMDBClient) GetTVGenres(ctx context.Context, language string) ([]Genre, error) {
	params := url.Values{}
	if language != "" {
		params.Set("language", language)
	}
	var raw tmdbGenreListRaw
	if err := c.get(ctx, "/genre/tv/list", params, &raw); err != nil {
		return nil, fmt.Errorf("getting tmdb tv genres: %w", err)
	}
	return raw.Genres, nil
}

// DiscoverMoviesOptions filters GetDiscoverMovies -- only the subset of upstream's filters #45
// ports (see this file's doc comment for the rest).
type DiscoverMoviesOptions struct {
	Page                  int
	Language              string
	Genre                 string // comma-separated TMDB genre ids, matching upstream
	Company               int    // TMDB company (studio) id, 0 means unfiltered -- #123
	Keyword               int    // TMDB keyword id, 0 means unfiltered -- #124
	PrimaryReleaseDateGte string // YYYY-MM-DD
	PrimaryReleaseDateLte string
	SortBy                string // e.g. "popularity.desc"; empty uses TMDB's own default
}

// GetDiscoverMovies lists movies matching opts, TMDB's own discover ranking/filtering.
// GET /discover/movie.
func (c *TMDBClient) GetDiscoverMovies(ctx context.Context, opts DiscoverMoviesOptions) (*SearchResponse, error) {
	params := url.Values{"page": {strconv.Itoa(max(opts.Page, 1))}, "include_adult": {"false"}}
	if opts.Language != "" {
		params.Set("language", opts.Language)
	}
	if opts.Genre != "" {
		params.Set("with_genres", opts.Genre)
	}
	if opts.Company != 0 {
		params.Set("with_companies", strconv.Itoa(opts.Company))
	}
	if opts.Keyword != 0 {
		params.Set("with_keywords", strconv.Itoa(opts.Keyword))
	}
	if opts.PrimaryReleaseDateGte != "" {
		params.Set("primary_release_date.gte", opts.PrimaryReleaseDateGte)
	}
	if opts.PrimaryReleaseDateLte != "" {
		params.Set("primary_release_date.lte", opts.PrimaryReleaseDateLte)
	}
	if opts.SortBy != "" {
		params.Set("sort_by", opts.SortBy)
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, "/discover/movie", params, &raw); err != nil {
		return nil, fmt.Errorf("discovering tmdb movies: %w", err)
	}
	return raw.toResponse(MediaTypeMovie), nil
}

// DiscoverTVOptions filters GetDiscoverTV -- see DiscoverMoviesOptions's doc comment.
type DiscoverTVOptions struct {
	Page            int
	Language        string
	Genre           string
	Network         int // TMDB network id, 0 means unfiltered
	Keyword         int // TMDB keyword id, 0 means unfiltered -- #124
	FirstAirDateGte string
	FirstAirDateLte string
	SortBy          string
}

// GetDiscoverTV lists TV shows matching opts. GET /discover/tv.
func (c *TMDBClient) GetDiscoverTV(ctx context.Context, opts DiscoverTVOptions) (*SearchResponse, error) {
	params := url.Values{"page": {strconv.Itoa(max(opts.Page, 1))}}
	if opts.Language != "" {
		params.Set("language", opts.Language)
	}
	if opts.Genre != "" {
		params.Set("with_genres", opts.Genre)
	}
	if opts.Network != 0 {
		params.Set("with_networks", strconv.Itoa(opts.Network))
	}
	if opts.Keyword != 0 {
		params.Set("with_keywords", strconv.Itoa(opts.Keyword))
	}
	if opts.FirstAirDateGte != "" {
		params.Set("first_air_date.gte", opts.FirstAirDateGte)
	}
	if opts.FirstAirDateLte != "" {
		params.Set("first_air_date.lte", opts.FirstAirDateLte)
	}
	if opts.SortBy != "" {
		params.Set("sort_by", opts.SortBy)
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, "/discover/tv", params, &raw); err != nil {
		return nil, fmt.Errorf("discovering tmdb tv shows: %w", err)
	}
	return raw.toResponse(MediaTypeTV), nil
}

// GetTrending lists trending items. mediaType is "all", "movie", or "tv"; timeWindow is "day" or
// "week". GET /trending/{media_type}/{time_window}.
func (c *TMDBClient) GetTrending(ctx context.Context, mediaType, timeWindow string, page int, language string) (*SearchResponse, error) {
	if mediaType != "movie" && mediaType != "tv" {
		mediaType = "all"
	}
	if timeWindow != "week" {
		timeWindow = "day"
	}
	params := url.Values{"page": {strconv.Itoa(max(page, 1))}}
	if language != "" {
		params.Set("language", language)
	}

	forced := MediaType("")
	if mediaType == "movie" {
		forced = MediaTypeMovie
	} else if mediaType == "tv" {
		forced = MediaTypeTV
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, fmt.Sprintf("/trending/%s/%s", mediaType, timeWindow), params, &raw); err != nil {
		return nil, fmt.Errorf("getting tmdb trending: %w", err)
	}
	return raw.toResponse(forced), nil
}

// GetUpcomingMovies lists movies releasing on or after today -- matching upstream's
// /movies/upcoming (a discover/movie call with primary_release_date.gte set to today, not
// TMDB's own distinct /movie/upcoming endpoint, which upstream deliberately doesn't use since it
// doesn't support the full discover filter set).
func (c *TMDBClient) GetUpcomingMovies(ctx context.Context, page int, language string, today string) (*SearchResponse, error) {
	return c.GetDiscoverMovies(ctx, DiscoverMoviesOptions{Page: page, Language: language, PrimaryReleaseDateGte: today})
}

// GetUpcomingTV lists TV shows airing on or after today, same reasoning as GetUpcomingMovies.
func (c *TMDBClient) GetUpcomingTV(ctx context.Context, page int, language string, today string) (*SearchResponse, error) {
	return c.GetDiscoverTV(ctx, DiscoverTVOptions{Page: page, Language: language, FirstAirDateGte: today})
}
