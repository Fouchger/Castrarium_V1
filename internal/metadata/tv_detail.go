// Original Castrarium work -- not a port. Extends TMDBClient (#19) with TV-show detail.
// GetTVShowDetails started as #44's narrow need (TVDB id + season list, to resolve "request all
// seasons"); #46 extends the same struct/call with the rest of a detail page's fields (credits,
// videos, genres, etc.) rather than adding a second, overlapping fetch -- #44's existing callers
// only read .TVDBID/.Seasons and are unaffected by the added fields.
package metadata

import (
	"context"
	"fmt"
	"net/url"
)

// TVSeasonSummary is one season's basic info from a TV show's TMDB detail response.
type TVSeasonSummary struct {
	SeasonNumber int    `json:"seasonNumber"`
	EpisodeCount int    `json:"episodeCount"`
	Name         string `json:"name"`
	PosterPath   string `json:"posterPath,omitempty"`
}

// tvSeasonSummaryRaw decodes a season straight off TMDB's own (snake_case) detail response --
// kept separate from the public, camelCase TVSeasonSummary so the API surface stays consistent
// with the rest of this project's JSON (see MovieDetail/TVShowDetail's own tags) without having
// to match TMDB's wire format.
type tvSeasonSummaryRaw struct {
	SeasonNumber int    `json:"season_number"`
	EpisodeCount int    `json:"episode_count"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
}

// TVShowDetail is a TV show's full TMDB detail page: enough for #44 (TVDB id, season list) and
// #46 (everything else -- credits, videos, genres, etc.).
type TVShowDetail struct {
	TMDBID           int               `json:"tmdbId"`
	TVDBID           int64             `json:"tvdbId,omitempty"`
	IMDBID           string            `json:"imdbId,omitempty"`
	Name             string            `json:"name"`
	Overview         string            `json:"overview,omitempty"`
	PosterPath       string            `json:"posterPath,omitempty"`
	BackdropPath     string            `json:"backdropPath,omitempty"`
	FirstAirDate     string            `json:"firstAirDate,omitempty"`
	VoteAverage      float64           `json:"voteAverage,omitempty"`
	NumberOfSeasons  int               `json:"numberOfSeasons,omitempty"`
	NumberOfEpisodes int               `json:"numberOfEpisodes,omitempty"`
	Genres           []Genre           `json:"genres"`
	Networks         []string          `json:"networks"`
	Seasons          []TVSeasonSummary `json:"seasons"`
	Cast             []CastMember      `json:"cast"`
	Crew             []CrewMember      `json:"crew"`
	Videos           []Video           `json:"videos"`
	// TMDBStatus/OriginalLanguage/ProductionCountries (#124's info sidebar) are plain top-level
	// fields TMDB's base /tv/{id} response already includes -- see MovieDetail's own comment on
	// why this is TMDBStatus, not Status (TVShowDetailResponse already has its own
	// Status *db.MediaStatus with the same json tag). TV has no budget/revenue (not a TMDB TV
	// field at all) and uses Networks above in place of a movie's production companies --
	// Seerr's own real sidebar does the same.
	TMDBStatus          string         `json:"tmdbStatus,omitempty"`
	OriginalLanguage    string         `json:"originalLanguage,omitempty"`
	ProductionCountries []string       `json:"productionCountries"`
	Recommendations     []SearchResult `json:"recommendations"`
	Keywords            []Genre        `json:"keywords"`
	// WatchProviders (#124's "Currently Streaming On" row) is already resolved to the region
	// GetTVShowDetails was called with -- see watch_providers.go's own doc comment.
	WatchProviders *WatchProviders `json:"watchProviders,omitempty"`
}

type tvDetailRaw struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	Overview         string  `json:"overview"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	FirstAirDate     string  `json:"first_air_date"`
	VoteAverage      float64 `json:"vote_average"`
	NumberOfSeasons  int     `json:"number_of_seasons"`
	NumberOfEpisodes int     `json:"number_of_episodes"`
	Genres           []Genre `json:"genres"`
	Status           string  `json:"status"`
	OriginalLanguage string  `json:"original_language"`
	Networks         []struct {
		Name string `json:"name"`
	} `json:"networks"`
	ProductionCountries []struct {
		Name string `json:"name"`
	} `json:"production_countries"`
	Seasons     []tvSeasonSummaryRaw `json:"seasons"`
	ExternalIDs struct {
		TVDBID int64  `json:"tvdb_id"`
		IMDBID string `json:"imdb_id"`
	} `json:"external_ids"`
	Credits         creditsRaw    `json:"credits"`
	Videos          videosRaw     `json:"videos"`
	Recommendations tmdbSearchRaw `json:"recommendations"`
	// A TV show's own keywords come back one level shallower than a movie's do (see
	// movie_detail.go's own raw struct) -- {"keywords": {"results": [...]}}, not
	// {"keywords": {"keywords": [...]}}. A real TMDB API asymmetry, verified against its own API
	// reference docs this session, not a guess.
	Keywords struct {
		Results []Genre `json:"results"`
	} `json:"keywords"`
	WatchProviders watchProvidersRaw `json:"watch/providers"`
}

// GetTVShowDetails fetches a TV show's full detail page. region resolves WatchProviders the same
// way GetMovieDetails's own region parameter does -- see that doc comment.
// GET /tv/{id}?append_to_response=external_ids,credits,videos,recommendations,keywords,watch/providers.
func (c *TMDBClient) GetTVShowDetails(ctx context.Context, id int, language, region string) (*TVShowDetail, error) {
	params := url.Values{"append_to_response": {"external_ids,credits,videos,recommendations,keywords,watch/providers"}}
	if language != "" {
		params.Set("language", language)
	}

	var raw tvDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/tv/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb tv show %d details: %w", id, err)
	}

	networks := make([]string, len(raw.Networks))
	for i, n := range raw.Networks {
		networks[i] = n.Name
	}
	countries := make([]string, len(raw.ProductionCountries))
	for i, pc := range raw.ProductionCountries {
		countries[i] = pc.Name
	}
	seasons := make([]TVSeasonSummary, len(raw.Seasons))
	for i, s := range raw.Seasons {
		seasons[i] = TVSeasonSummary{SeasonNumber: s.SeasonNumber, EpisodeCount: s.EpisodeCount, Name: s.Name, PosterPath: s.PosterPath}
	}

	return &TVShowDetail{
		TMDBID: raw.ID, TVDBID: raw.ExternalIDs.TVDBID, IMDBID: raw.ExternalIDs.IMDBID,
		Name: raw.Name, Overview: raw.Overview, PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath,
		FirstAirDate: raw.FirstAirDate, VoteAverage: raw.VoteAverage,
		NumberOfSeasons: raw.NumberOfSeasons, NumberOfEpisodes: raw.NumberOfEpisodes,
		Genres: raw.Genres, Networks: networks, Seasons: seasons,
		Cast: raw.Credits.toCast(), Crew: raw.Credits.toCrew(), Videos: raw.Videos.toVideos(),
		TMDBStatus: raw.Status, OriginalLanguage: raw.OriginalLanguage, ProductionCountries: countries,
		Recommendations: raw.Recommendations.toResponse(MediaTypeTV).Results,
		Keywords:        raw.Keywords.Results,
		WatchProviders:  raw.WatchProviders.resolve(region),
	}, nil
}
