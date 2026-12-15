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
	SeasonNumber int    `json:"season_number"`
	EpisodeCount int    `json:"episode_count"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
}

// TVShowDetail is a TV show's full TMDB detail page: enough for #44 (TVDB id, season list) and
// #46 (everything else -- credits, videos, genres, etc.).
type TVShowDetail struct {
	TMDBID           int
	TVDBID           int64
	IMDBID           string
	Name             string
	Overview         string
	PosterPath       string
	BackdropPath     string
	FirstAirDate     string
	VoteAverage      float64
	NumberOfSeasons  int
	NumberOfEpisodes int
	Genres           []Genre
	Networks         []string
	Seasons          []TVSeasonSummary
	Cast             []CastMember
	Crew             []CrewMember
	Videos           []Video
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
	Seasons     []TVSeasonSummary `json:"seasons"`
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

	return &TVShowDetail{
		TMDBID: raw.ID, TVDBID: raw.ExternalIDs.TVDBID, IMDBID: raw.ExternalIDs.IMDBID,
		Name: raw.Name, Overview: raw.Overview, PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath,
		FirstAirDate: raw.FirstAirDate, VoteAverage: raw.VoteAverage,
		NumberOfSeasons: raw.NumberOfSeasons, NumberOfEpisodes: raw.NumberOfEpisodes,
		Genres: raw.Genres, Networks: networks, Seasons: raw.Seasons,
		Cast: raw.Credits.toCast(), Crew: raw.Credits.toCrew(), Videos: raw.Videos.toVideos(),
	}, nil
}
