// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file server/api/
// tautulli.ts (read in full this session), commit 66153957142510de2e3a79012322ae67f95c824a.
// Originally licensed under MIT. Ported/modified on 2026-12-18.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the three calls #170 needs are ported (server info, a user's own watch
// stats, a user's own watch history) -- upstream's get_item_watch_time_stats/get_item_user_stats
// (per-title stats shown on an admin's "Manage" slide-over, not this issue's scope) aren't
// ported. getUserWatchHistory's upstream pagination (page through get_history 100 rows at a
// time, deduping by grandparent/parent/plain rating key, until 20 unique titles or the server
// runs out) is reproduced as-is -- it's exactly how Tautulli's own grouping of a multi-episode
// binge into one row works, not an arbitrary choice to simplify away.
package tautulli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// Client talks to one Tautulli instance's REST API (a single /api/v2 endpoint, dispatched by a
// "cmd" query parameter) on behalf of a configured API key.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewClient builds a Client against baseURL (see mediaservers.ServerConfig.BaseURL() for the
// scheme/hostname/port/urlBase assembly Castrarium already uses for Radarr/Sonarr).
func NewClient(baseURL, apiKey string) *Client {
	return &Client{baseURL: baseURL, apiKey: apiKey, httpClient: http.DefaultClient}
}

// HistoryRecord is one watched title from Tautulli's own get_history response -- only the
// fields #170 needs to resolve a title (via internal/auth.PlexServerClient) and render it.
type HistoryRecord struct {
	RatingKey            int    `json:"rating_key"`
	GrandparentRatingKey int    `json:"grandparent_rating_key"`
	ParentRatingKey      int    `json:"parent_rating_key"`
	MediaType            string `json:"media_type"` // "movie" or "episode"
	Title                string `json:"title"`
}

type tautulliResponse[T any] struct {
	Response struct {
		Result  string `json:"result"`
		Message string `json:"message"`
		Data    T      `json:"data"`
	} `json:"response"`
}

type watchStatsEntry struct {
	TotalPlays int `json:"total_plays"`
}

type historyPage struct {
	Data []HistoryRecord `json:"data"`
}

func (c *Client) get(ctx context.Context, cmd string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	}
	params.Set("cmd", cmd)
	params.Set("apikey", c.apiKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v2?"+params.Encode(), nil)
	if err != nil {
		return fmt.Errorf("building tautulli request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("contacting tautulli: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tautulli returned status %d for %s", resp.StatusCode, cmd)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding tautulli response for %s: %w", cmd, err)
	}
	return nil
}

// TestConnection confirms the configured host/API key actually reach a real Tautulli instance --
// backs the Settings page's own "Test Connection" action.
func (c *Client) TestConnection(ctx context.Context) error {
	var resp tautulliResponse[json.RawMessage]
	if err := c.get(ctx, "get_tautulli_info", nil, &resp); err != nil {
		return err
	}
	if resp.Response.Result != "success" {
		return fmt.Errorf("tautulli: %s", resp.Response.Message)
	}
	return nil
}

// GetUserWatchStats returns plexUserID's all-time total play count.
func (c *Client) GetUserWatchStats(ctx context.Context, plexUserID string) (int, error) {
	var resp tautulliResponse[[]watchStatsEntry]
	params := url.Values{"user_id": {plexUserID}, "query_days": {"0"}, "grouping": {"1"}}
	if err := c.get(ctx, "get_user_watch_time_stats", params, &resp); err != nil {
		return 0, err
	}
	if resp.Response.Result != "success" {
		return 0, fmt.Errorf("tautulli: %s", resp.Response.Message)
	}
	if len(resp.Response.Data) == 0 {
		return 0, nil
	}
	return resp.Response.Data[0].TotalPlays, nil
}

// GetUserWatchHistory returns plexUserID's up-to-20 most recently watched, distinct titles
// (movies and TV episodes, grouped to one row per show/movie) -- matching upstream's own
// paginate-until-20-unique loop.
func (c *Client) GetUserWatchHistory(ctx context.Context, plexUserID string) ([]HistoryRecord, error) {
	const take = 100
	const wantUnique = 20
	// A safety cap beyond upstream's own unbounded "page until 20 unique titles" loop -- a
	// pathological history (many thousands of plays of only a handful of distinct titles) could
	// otherwise page forever. 20 pages (2000 records) comfortably covers any realistic history.
	const maxPages = 20

	seen := make(map[int]bool)
	var results []HistoryRecord
	for page := 0; page < maxPages; page++ {
		start := page * take
		var resp tautulliResponse[historyPage]
		params := url.Values{
			"grouping":     {"1"},
			"order_column": {"date"},
			"order_dir":    {"desc"},
			"user_id":      {plexUserID},
			"media_type":   {"movie,episode"},
			"length":       {fmt.Sprintf("%d", take)},
			"start":        {fmt.Sprintf("%d", start)},
		}
		if err := c.get(ctx, "get_history", params, &resp); err != nil {
			return nil, err
		}
		if resp.Response.Result != "success" {
			return nil, fmt.Errorf("tautulli: %s", resp.Response.Message)
		}
		if len(resp.Response.Data.Data) == 0 {
			return results, nil
		}

		for _, record := range resp.Response.Data.Data {
			dedupKey := record.RatingKey
			if record.GrandparentRatingKey != 0 {
				dedupKey = record.GrandparentRatingKey
			} else if record.ParentRatingKey != 0 {
				dedupKey = record.ParentRatingKey
			}
			if seen[dedupKey] {
				continue
			}
			seen[dedupKey] = true
			results = append(results, record)
			if len(results) >= wantUnique {
				return results, nil
			}
		}
	}
	return results, nil
}
