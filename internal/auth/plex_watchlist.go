// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/api/plextv.ts's getWatchlist (and its fetchWatchlistItemMetadata helper), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream's node-cache result caching (with ETag/If-None-Match revalidation)
// and its 5-way-concurrent metadata fetch are both dropped -- fetched sequentially here instead,
// a deliberate simplification given Plex paginates to at most ~20-50 items per call and this is
// a read-mostly, occasionally-refreshed view, not a hot path. Revisit if watchlist sizes or
// request volume ever make that a real cost.
package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// PlexWatchlistItem is one title on a Plex account's watchlist, with just enough identifying
// info to match it against Castrarium's own Media records.
type PlexWatchlistItem struct {
	RatingKey string
	TMDBID    int
	TVDBID    int
	Type      string // "movie" or "show"
	Title     string
}

// PlexWatchlistPage is one page of a Plex account's watchlist.
type PlexWatchlistPage struct {
	Offset    int
	Size      int
	TotalSize int
	Items     []PlexWatchlistItem
}

type plexWatchlistListResponse struct {
	MediaContainer struct {
		TotalSize int `json:"totalSize"`
		Metadata  []struct {
			RatingKey string `json:"ratingKey"`
		} `json:"Metadata"`
		Video []struct {
			RatingKey string `json:"ratingKey"`
		} `json:"Video"`
	} `json:"MediaContainer"`
}

type plexWatchlistMetadataResponse struct {
	MediaContainer struct {
		Metadata []plexWatchlistItemRaw `json:"Metadata"`
		Video    []plexWatchlistItemRaw `json:"Video"`
	} `json:"MediaContainer"`
}

type plexWatchlistItemRaw struct {
	RatingKey string `json:"ratingKey"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Guid      []struct {
		ID string `json:"id"`
	} `json:"Guid"`
}

// GetWatchlist fetches one page of the client's Plex account's watchlist, resolving each item's
// TMDB id. Items Plex has no TMDB guid for are dropped, matching upstream.
// GET https://discover.provider.plex.tv/library/sections/watchlist/all, then
// GET .../library/metadata/{ratingKey} per item.
func (c *PlexClient) GetWatchlist(ctx context.Context, offset, size int) (*PlexWatchlistPage, error) {
	if size <= 0 {
		size = 20
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.discoverBaseURL+"/library/sections/watchlist/all", nil)
	if err != nil {
		return nil, fmt.Errorf("building plex watchlist request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	req.Header.Set("Accept", "application/json")
	q := req.URL.Query()
	q.Set("X-Plex-Container-Start", strconv.Itoa(offset))
	q.Set("X-Plex-Container-Size", strconv.Itoa(size))
	req.URL.RawQuery = q.Encode()

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching plex watchlist: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plex watchlist request returned status %d", resp.StatusCode)
	}

	var list plexWatchlistListResponse
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("decoding plex watchlist response: %w", err)
	}

	ratingKeys := make([]string, 0, len(list.MediaContainer.Metadata)+len(list.MediaContainer.Video))
	for _, m := range list.MediaContainer.Metadata {
		ratingKeys = append(ratingKeys, m.RatingKey)
	}
	for _, v := range list.MediaContainer.Video {
		ratingKeys = append(ratingKeys, v.RatingKey)
	}

	var items []PlexWatchlistItem
	for _, ratingKey := range ratingKeys {
		item, err := c.fetchWatchlistItemMetadata(ctx, ratingKey)
		if err != nil {
			return nil, fmt.Errorf("fetching watchlist item %s: %w", ratingKey, err)
		}
		if item == nil || item.TMDBID == 0 {
			continue
		}
		items = append(items, *item)
	}

	return &PlexWatchlistPage{Offset: offset, Size: size, TotalSize: list.MediaContainer.TotalSize, Items: items}, nil
}

func (c *PlexClient) fetchWatchlistItemMetadata(ctx context.Context, ratingKey string) (*PlexWatchlistItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.discoverBaseURL+"/library/metadata/"+ratingKey, nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling plex: %w", err)
	}
	defer resp.Body.Close()

	// A 404 means the item was removed from Plex's discover catalog -- skip it, not an error,
	// matching upstream.
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plex metadata request returned status %d", resp.StatusCode)
	}

	var parsed plexWatchlistMetadataResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding plex metadata response: %w", err)
	}

	var raw *plexWatchlistItemRaw
	if len(parsed.MediaContainer.Metadata) > 0 {
		raw = &parsed.MediaContainer.Metadata[0]
	} else if len(parsed.MediaContainer.Video) > 0 {
		raw = &parsed.MediaContainer.Video[0]
	}
	if raw == nil {
		return nil, nil
	}

	item := PlexWatchlistItem{RatingKey: raw.RatingKey, Type: raw.Type, Title: raw.Title}
	for _, guid := range raw.Guid {
		if id, ok := strings.CutPrefix(guid.ID, "tmdb://"); ok {
			item.TMDBID, _ = strconv.Atoi(id)
		}
		if id, ok := strings.CutPrefix(guid.ID, "tvdb://"); ok {
			item.TVDBID, _ = strconv.Atoi(id)
		}
	}
	return &item, nil
}
