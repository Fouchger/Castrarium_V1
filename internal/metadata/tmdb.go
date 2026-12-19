// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/api/themoviedb/index.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the endpoints search needs are ported (search/multi/movie/tv, movie/tv/
// person detail by id, find-by-external-id) -- the much larger movie/tv "full details"
// append_to_response surface (credits, videos, keywords, release_dates, watch/providers, the
// same-language-trailer-fallback step) is out of scope for #19 and not ported here.
//
// **Does NOT reuse upstream's embedded TMDB API key** (`431a8708161bcd1f1fbe7536137e61ed`,
// visible in their public source). That key is sct/the Seerr project's own registered TMDB
// credential, not something a different application is entitled to ride on -- Castrarium
// requires its own key via config (CASTRARIUM_TMDB_API_KEY), which anyone can register for free.
// This is a deliberate, necessary divergence, not an oversight.
//
// Error handling also deliberately does not replicate upstream's swallow-errors-into-an-
// empty-result behavior for the search endpoints (confirmed in the actual client: searchMulti/
// searchMovies/searchTvShows catch and return `{results: []}`, while the detail/find endpoints
// rethrow) -- every method here returns a real error instead, which is both more idiomatic Go
// and means a TMDB outage isn't silently reported to the user as "no results found."
package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// DefaultTMDBBaseURL is TMDB's real v3 API host, used in production.
const DefaultTMDBBaseURL = "https://api.themoviedb.org/3"

// MediaType discriminates a SearchResult.
type MediaType string

const (
	MediaTypeMovie  MediaType = "movie"
	MediaTypeTV     MediaType = "tv"
	MediaTypePerson MediaType = "person"
)

// SearchResult is one item in a SearchResponse, normalized across every TMDB endpoint this
// client calls -- movie/tv/person results all fit the same shape, with fields that don't apply
// left at their zero value rather than split across per-type structs, matching how upstream's
// mapper produces one flat result list too.
type SearchResult struct {
	ID           int       `json:"id"`
	MediaType    MediaType `json:"mediaType"`
	Title        string    `json:"title,omitempty"`        // movie
	Name         string    `json:"name,omitempty"`         // tv, person
	Overview     string    `json:"overview,omitempty"`     // movie, tv
	PosterPath   string    `json:"posterPath,omitempty"`   // movie, tv, person (profile image)
	BackdropPath string    `json:"backdropPath,omitempty"` // movie, tv (#310's login backdrop fader)
	ReleaseDate  string    `json:"releaseDate,omitempty"`  // movie
	FirstAirDate string    `json:"firstAirDate,omitempty"` // tv
	VoteAverage  float64   `json:"voteAverage,omitempty"`  // movie, tv
	Popularity   float64   `json:"popularity,omitempty"`   // movie, tv, person
}

// TMDBAttributionNotice is the exact text TMDB's API Terms of Use (section 3, "Attribution",
// https://www.themoviedb.org/api-terms-of-use, last updated 2023-10-20) require Castrarium to
// display prominently wherever TMDB-sourced data appears -- a usage-terms obligation on using
// their API/data, entirely separate from the GPL-3.0/MIT code-attribution ledger in
// THIRD_PARTY_LICENSES/. See /NOTICE.md's "Data and API attribution obligations" section for the
// full requirement (TMDB also requires displaying their logo, which this backend cannot satisfy
// on its own -- there is no UI yet to render it in; see issue #20).
const TMDBAttributionNotice = "This product uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB."

// SearchResponse is the envelope every search path (the four id/year providers and the plain-text
// fallback) returns, matching upstream's {page, totalPages, totalResults, results} shape, plus
// Attribution (Castrarium's own addition, not present upstream) carrying TMDBAttributionNotice so
// any consumer of this response -- today nothing, eventually a UI -- has the required notice
// available right alongside the TMDB data it applies to.
type SearchResponse struct {
	Page         int            `json:"page"`
	TotalPages   int            `json:"totalPages"`
	TotalResults int            `json:"totalResults"`
	Results      []SearchResult `json:"results"`
	Attribution  string         `json:"attribution"`
}

// TMDBClient talks to TMDB's v3 API using Castrarium's own API key.
type TMDBClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewTMDBClient builds a TMDBClient against the real TMDB API.
func NewTMDBClient(apiKey string) *TMDBClient {
	return NewTMDBClientWithBaseURL(DefaultTMDBBaseURL, apiKey)
}

// NewTMDBClientWithBaseURL builds a TMDBClient against baseURL -- for tests, pointing at a fake
// TMDB (httptest.Server) instead of the real one.
func NewTMDBClientWithBaseURL(baseURL, apiKey string) *TMDBClient {
	return &TMDBClient{baseURL: baseURL, apiKey: apiKey, httpClient: http.DefaultClient}
}

func (c *TMDBClient) get(ctx context.Context, path string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	}
	params.Set("api_key", c.apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+params.Encode(), nil)
	if err != nil {
		return fmt.Errorf("building tmdb request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("contacting tmdb: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb returned status %d for %s", resp.StatusCode, path)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding tmdb response for %s: %w", path, err)
	}
	return nil
}

type tmdbMultiResultRaw struct {
	ID           int     `json:"id"`
	MediaType    string  `json:"media_type"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Overview     string  `json:"overview"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	VoteAverage  float64 `json:"vote_average"`
	Popularity   float64 `json:"popularity"`
}

func (r tmdbMultiResultRaw) toSearchResult(forcedMediaType MediaType) SearchResult {
	mt := MediaType(r.MediaType)
	if forcedMediaType != "" {
		mt = forcedMediaType
	}
	return SearchResult{
		ID:           r.ID,
		MediaType:    mt,
		Title:        r.Title,
		Name:         r.Name,
		Overview:     r.Overview,
		PosterPath:   r.PosterPath,
		BackdropPath: r.BackdropPath,
		ReleaseDate:  r.ReleaseDate,
		FirstAirDate: r.FirstAirDate,
		VoteAverage:  r.VoteAverage,
		Popularity:   r.Popularity,
	}
}

type tmdbSearchRaw struct {
	Page         int                  `json:"page"`
	Results      []tmdbMultiResultRaw `json:"results"`
	TotalPages   int                  `json:"total_pages"`
	TotalResults int                  `json:"total_results"`
}

func (r tmdbSearchRaw) toResponse(forcedMediaType MediaType) *SearchResponse {
	results := make([]SearchResult, len(r.Results))
	for i, raw := range r.Results {
		results[i] = raw.toSearchResult(forcedMediaType)
	}
	return &SearchResponse{
		Page:         r.Page,
		TotalPages:   r.TotalPages,
		TotalResults: r.TotalResults,
		Results:      results,
		Attribution:  TMDBAttributionNotice,
	}
}

// SearchMulti is TMDB's combined movie+tv+person text search. GET /search/multi.
func (c *TMDBClient) SearchMulti(ctx context.Context, query string, page int, language string) (*SearchResponse, error) {
	params := url.Values{
		"query":         {query},
		"page":          {strconv.Itoa(page)},
		"include_adult": {"false"},
	}
	if language != "" {
		params.Set("language", language)
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, "/search/multi", params, &raw); err != nil {
		return nil, fmt.Errorf("searching tmdb: %w", err)
	}
	return raw.toResponse(""), nil
}

// SearchMovies searches movies only, optionally filtered to a release year. GET /search/movie.
func (c *TMDBClient) SearchMovies(ctx context.Context, query string, page, year int, language string) (*SearchResponse, error) {
	params := url.Values{
		"query":         {query},
		"page":          {strconv.Itoa(page)},
		"include_adult": {"false"},
	}
	if language != "" {
		params.Set("language", language)
	}
	if year != 0 {
		params.Set("primary_release_year", strconv.Itoa(year))
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, "/search/movie", params, &raw); err != nil {
		return nil, fmt.Errorf("searching tmdb movies: %w", err)
	}
	return raw.toResponse(MediaTypeMovie), nil
}

// SearchTVShows searches TV shows only, optionally filtered to a first-air year. GET /search/tv.
func (c *TMDBClient) SearchTVShows(ctx context.Context, query string, page, year int, language string) (*SearchResponse, error) {
	params := url.Values{
		"query":         {query},
		"page":          {strconv.Itoa(page)},
		"include_adult": {"false"},
	}
	if language != "" {
		params.Set("language", language)
	}
	if year != 0 {
		params.Set("first_air_date_year", strconv.Itoa(year))
	}

	var raw tmdbSearchRaw
	if err := c.get(ctx, "/search/tv", params, &raw); err != nil {
		return nil, fmt.Errorf("searching tmdb tv shows: %w", err)
	}
	return raw.toResponse(MediaTypeTV), nil
}

type tmdbDetailRaw struct {
	ID           int     `json:"id"`
	Title        string  `json:"title"`
	Name         string  `json:"name"`
	Overview     string  `json:"overview"`
	PosterPath   string  `json:"poster_path"`
	ReleaseDate  string  `json:"release_date"`
	FirstAirDate string  `json:"first_air_date"`
	VoteAverage  float64 `json:"vote_average"`
	Popularity   float64 `json:"popularity"`
}

// GetMovie fetches minimal movie details by id, enough to populate a SearchResult (the
// tmdb: provider needs this; full details with credits/videos/etc. are out of scope). GET /movie/{id}.
func (c *TMDBClient) GetMovie(ctx context.Context, id int, language string) (*SearchResult, error) {
	params := url.Values{}
	if language != "" {
		params.Set("language", language)
	}

	var raw tmdbDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/movie/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb movie %d: %w", id, err)
	}
	return &SearchResult{
		ID: raw.ID, MediaType: MediaTypeMovie, Title: raw.Title, Overview: raw.Overview,
		PosterPath: raw.PosterPath, ReleaseDate: raw.ReleaseDate,
		VoteAverage: raw.VoteAverage, Popularity: raw.Popularity,
	}, nil
}

// GetTVShow fetches minimal TV show details by id. GET /tv/{id}.
func (c *TMDBClient) GetTVShow(ctx context.Context, id int, language string) (*SearchResult, error) {
	params := url.Values{}
	if language != "" {
		params.Set("language", language)
	}

	var raw tmdbDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/tv/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb tv show %d: %w", id, err)
	}
	return &SearchResult{
		ID: raw.ID, MediaType: MediaTypeTV, Name: raw.Name, Overview: raw.Overview,
		PosterPath: raw.PosterPath, FirstAirDate: raw.FirstAirDate,
		VoteAverage: raw.VoteAverage, Popularity: raw.Popularity,
	}, nil
}

// GetPerson fetches person details by id. GET /person/{id}.
func (c *TMDBClient) GetPerson(ctx context.Context, id int, language string) (*SearchResult, error) {
	params := url.Values{}
	if language != "" {
		params.Set("language", language)
	}

	var raw tmdbDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/person/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb person %d: %w", id, err)
	}
	return &SearchResult{
		ID: raw.ID, MediaType: MediaTypePerson, Name: raw.Name,
		PosterPath: raw.PosterPath, Popularity: raw.Popularity,
	}, nil
}

type tmdbFindRaw struct {
	MovieResults  []tmdbMultiResultRaw `json:"movie_results"`
	TVResults     []tmdbMultiResultRaw `json:"tv_results"`
	PersonResults []tmdbMultiResultRaw `json:"person_results"`
}

// FindByExternalID resolves an external id (IMDb or TheTVDB) to TMDB results. source must be
// "imdb_id" or "tvdb_id". GET /find/{externalID}. The /find endpoint doesn't return media_type on
// its own, so each result is tagged manually from which bucket it came from, matching upstream.
func (c *TMDBClient) FindByExternalID(ctx context.Context, externalID, source, language string) (*SearchResponse, error) {
	params := url.Values{"external_source": {source}}
	if language != "" {
		params.Set("language", language)
	}

	var raw tmdbFindRaw
	if err := c.get(ctx, "/find/"+externalID, params, &raw); err != nil {
		return nil, fmt.Errorf("finding tmdb result for external id %s: %w", externalID, err)
	}

	var results []SearchResult
	for _, r := range raw.MovieResults {
		results = append(results, r.toSearchResult(MediaTypeMovie))
	}
	for _, r := range raw.TVResults {
		results = append(results, r.toSearchResult(MediaTypeTV))
	}
	for _, r := range raw.PersonResults {
		results = append(results, r.toSearchResult(MediaTypePerson))
	}

	return &SearchResponse{Page: 1, TotalPages: 1, TotalResults: len(results), Results: results, Attribution: TMDBAttributionNotice}, nil
}
