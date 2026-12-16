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
}

type movieDetailRaw struct {
	ID           int        `json:"id"`
	IMDBID       string     `json:"imdb_id"`
	Title        string     `json:"title"`
	Overview     string     `json:"overview"`
	PosterPath   string     `json:"poster_path"`
	BackdropPath string     `json:"backdrop_path"`
	ReleaseDate  string     `json:"release_date"`
	Runtime      int        `json:"runtime"`
	VoteAverage  float64    `json:"vote_average"`
	Genres       []Genre    `json:"genres"`
	Credits      creditsRaw `json:"credits"`
	Videos       videosRaw  `json:"videos"`
}

// GetMovieDetails fetches a movie's full detail page.
// GET /movie/{id}?append_to_response=credits,videos.
func (c *TMDBClient) GetMovieDetails(ctx context.Context, id int, language string) (*MovieDetail, error) {
	params := url.Values{"append_to_response": {"credits,videos"}}
	if language != "" {
		params.Set("language", language)
	}

	var raw movieDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/movie/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb movie %d details: %w", id, err)
	}

	return &MovieDetail{
		TMDBID: raw.ID, IMDBID: raw.IMDBID, Title: raw.Title, Overview: raw.Overview,
		PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath, ReleaseDate: raw.ReleaseDate,
		Runtime: raw.Runtime, VoteAverage: raw.VoteAverage, Genres: raw.Genres,
		Cast: raw.Credits.toCast(), Crew: raw.Credits.toCrew(), Videos: raw.Videos.toVideos(),
	}, nil
}
