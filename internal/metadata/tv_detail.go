// Original Castrarium work -- not a port. Extends TMDBClient (#19) with just enough TV-show
// detail for #44 (Request workflow) to resolve "request all seasons" and populate a TVDB id on
// the Media record it creates -- full detail (credits, videos, similar/recommended, etc.) is
// #46's job, not duplicated here.
package metadata

import (
	"context"
	"fmt"
	"net/url"
)

// TVSeasonSummary is one season's basic info from a TV show's TMDB detail response.
type TVSeasonSummary struct {
	SeasonNumber int `json:"season_number"`
	EpisodeCount int `json:"episode_count"`
}

// TVShowDetail is the subset of a TV show's TMDB detail #44 needs: its TVDB id (Castrarium's
// own Media/MediaRequest rows key TV titles on TVDB id, matching Sonarr) and season list.
type TVShowDetail struct {
	TMDBID  int
	TVDBID  int64
	Seasons []TVSeasonSummary
}

type tvDetailRaw struct {
	ID          int               `json:"id"`
	Seasons     []TVSeasonSummary `json:"seasons"`
	ExternalIDs struct {
		TVDBID int64 `json:"tvdb_id"`
	} `json:"external_ids"`
}

// GetTVShowDetails fetches a TV show's TVDB id and season list.
// GET /tv/{id}?append_to_response=external_ids.
func (c *TMDBClient) GetTVShowDetails(ctx context.Context, id int, language string) (*TVShowDetail, error) {
	params := url.Values{"append_to_response": {"external_ids"}}
	if language != "" {
		params.Set("language", language)
	}

	var raw tvDetailRaw
	if err := c.get(ctx, fmt.Sprintf("/tv/%d", id), params, &raw); err != nil {
		return nil, fmt.Errorf("fetching tmdb tv show %d details: %w", id, err)
	}
	return &TVShowDetail{TMDBID: raw.ID, TVDBID: raw.ExternalIDs.TVDBID, Seasons: raw.Seasons}, nil
}
