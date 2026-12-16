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
	Networks         []struct {
		Name string `json:"name"`
	} `json:"networks"`
	Seasons     []tvSeasonSummaryRaw `json:"seasons"`
	ExternalIDs struct {
		TVDBID int64  `json:"tvdb_id"`
		IMDBID string `json:"imdb_id"`
	} `json:"external_ids"`
	Credits creditsRaw `json:"credits"`
	Videos  videosRaw  `json:"videos"`
}

// GetTVShowDetails fetches a TV show's full detail page.
// GET /tv/{id}?append_to_response=external_ids,credits,videos.
func (c *TMDBClient) GetTVShowDetails(ctx context.Context, id int, language string) (*TVShowDetail, error) {
	params := url.Values{"append_to_response": {"external_ids,credits,videos"}}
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
	}, nil
}
