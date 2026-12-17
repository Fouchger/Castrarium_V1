// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/api/plexapi.ts's PlexAPI.getLibraries/getRecentlyAdded (read in full this session),
// commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-17. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: this is a Plex *server* client (an admin-configured host:port + server token,
// #123), a different thing entirely from PlexClient above (which talks to the fixed, well-known
// plex.tv/discover.provider.plex.tv hosts on behalf of a user's own account token) -- kept as its
// own type rather than overloading PlexClient with a second, variable base URL. Upstream's
// getRecentlyAdded queries TV at the *episode* level (type=4, to catch newly added episodes of
// an already-known show) and separately resolves each episode's parent show; this instead queries
// TV at the *show* level (type=2, same as a plain library listing) -- newly *added shows* only,
// not new episodes of an existing show. A real, deliberate simplification given #123's actual
// scope (a Discover row, not Seerr's full library-scan subsystem -- see internal/discover's own
// RecentlyAdded doc comment) -- revisit if "new episode" granularity is ever specifically asked
// for.
package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"context"
)

// PlexLibrary is one library section on a Plex server.
type PlexLibrary struct {
	Key   string
	Title string
	Type  string // "movie" or "show" (also "artist", "photo", etc. -- callers filter)
	Agent string // "com.plexapp.agents.none" means no metadata agent (e.g. a personal video
	// library) -- upstream skips these, and callers here should too.
}

// PlexServerItem is one title found in a Plex server library's recently-added listing, with
// just enough identifying info to match it against Castrarium's own Media records -- same shape
// as PlexWatchlistItem's own TMDB-id-or-drop-it posture.
type PlexServerItem struct {
	RatingKey string
	TMDBID    int
	Type      string // "movie" or "show"
	Title     string
	AddedAt   time.Time
}

type plexLibrariesResponse struct {
	MediaContainer struct {
		Directory []struct {
			Key   string `json:"key"`
			Title string `json:"title"`
			Type  string `json:"type"`
			Agent string `json:"agent"`
		} `json:"Directory"`
	} `json:"MediaContainer"`
}

type plexLibraryItemRaw struct {
	RatingKey string `json:"ratingKey"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	AddedAt   int64  `json:"addedAt"`
	Guid      []struct {
		ID string `json:"id"`
	} `json:"Guid"`
}

type plexLibraryContentsResponse struct {
	MediaContainer struct {
		Metadata []plexLibraryItemRaw `json:"Metadata"`
	} `json:"MediaContainer"`
}

// PlexServerClient talks directly to one admin-configured Plex Media Server instance (its own
// REST API, not plex.tv) -- #123's "Recently Added" row.
type PlexServerClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewPlexServerClient builds a PlexServerClient against baseURL (e.g. "http://192.168.1.5:32400"),
// authenticating with the given server access token.
func NewPlexServerClient(baseURL, token string) *PlexServerClient {
	return &PlexServerClient{baseURL: baseURL, token: token, httpClient: http.DefaultClient}
}

func (c *PlexServerClient) get(ctx context.Context, path string, query map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("X-Plex-Token", c.token)
	req.Header.Set("Accept", "application/json")
	q := req.URL.Query()
	for k, v := range query {
		q.Set(k, v)
	}
	req.URL.RawQuery = q.Encode()

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("calling plex server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("plex server request returned status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding plex server response: %w", err)
	}
	return nil
}

// FindRatingKey searches every library section of the matching type (mediaType "movie" or
// "show"; anything else returns "", false, nil) for an item whose TMDB guid matches tmdbID,
// returning its ratingKey -- #124's "Play on Plex" deep link. A live, on-demand search, not a
// persisted index (see this file's own doc comment and #133's tracking issue for why there's no
// library-scan subsystem to maintain one with).
//
// Plex has no reliable, documented way to filter a library section by an external guid
// server-side (confirmed this session) -- this fetches and scans a whole section's contents per
// call instead, same as GetRecentlyAdded's own approach but without that method's addedAt/sort
// filter, since every item needs checking, not just recent ones. Acceptable for a single
// admin-triggered detail-page load; would need revisiting (e.g. a persisted index, once #133's
// scheduler has an actual job to hang one off of) if this ever needs to run at higher volume.
func (c *PlexServerClient) FindRatingKey(ctx context.Context, tmdbID int, mediaType string) (string, bool, error) {
	var plexType string
	switch mediaType {
	case "movie":
		plexType = "1"
	case "show":
		plexType = "2"
	default:
		return "", false, nil
	}

	libraries, err := c.GetLibraries(ctx)
	if err != nil {
		return "", false, err
	}

	for _, lib := range libraries {
		if lib.Type != mediaType || lib.Agent == "com.plexapp.agents.none" {
			continue
		}
		var raw plexLibraryContentsResponse
		if err := c.get(ctx, "/library/sections/"+lib.Key+"/all", map[string]string{"type": plexType, "includeGuids": "1"}, &raw); err != nil {
			return "", false, err
		}
		for _, item := range raw.MediaContainer.Metadata {
			for _, guid := range item.Guid {
				id, ok := strings.CutPrefix(guid.ID, "tmdb://")
				if !ok {
					continue
				}
				if n, _ := strconv.Atoi(id); n == tmdbID {
					return item.RatingKey, true, nil
				}
			}
		}
	}
	return "", false, nil
}

// GetMetadataByRatingKey resolves a single Plex rating key (a movie's own, or a TV show's --
// never an episode's own key; callers pass the *show's* grandparent_rating_key for an episode,
// matching upstream's own "look up the show, not the episode" posture) to its TMDB id and media
// type ("movie" or "show") -- #170's watch-history resolution, the reverse direction of
// FindRatingKey above. found is false if the item has no TMDB guid (or doesn't exist at all).
// GET /library/metadata/{ratingKey}?includeGuids=1.
func (c *PlexServerClient) GetMetadataByRatingKey(ctx context.Context, ratingKey string) (tmdbID int, mediaType string, found bool, err error) {
	var raw plexLibraryContentsResponse
	if err := c.get(ctx, "/library/metadata/"+ratingKey, map[string]string{"includeGuids": "1"}, &raw); err != nil {
		return 0, "", false, err
	}
	if len(raw.MediaContainer.Metadata) == 0 {
		return 0, "", false, nil
	}
	item := raw.MediaContainer.Metadata[0]
	for _, guid := range item.Guid {
		id, ok := strings.CutPrefix(guid.ID, "tmdb://")
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(id)
		return n, item.Type, n != 0, nil
	}
	return 0, "", false, nil
}

// GetLibraries lists every library section on the server. GET /library/sections.
func (c *PlexServerClient) GetLibraries(ctx context.Context) ([]PlexLibrary, error) {
	var raw plexLibrariesResponse
	if err := c.get(ctx, "/library/sections", nil, &raw); err != nil {
		return nil, err
	}
	libraries := make([]PlexLibrary, 0, len(raw.MediaContainer.Directory))
	for _, d := range raw.MediaContainer.Directory {
		libraries = append(libraries, PlexLibrary{Key: d.Key, Title: d.Title, Type: d.Type, Agent: d.Agent})
	}
	return libraries, nil
}

// GetRecentlyAdded lists items added to library sectionKey on or after addedAfter, newest first.
// mediaType is "movie" or "show" (anything else returns no results, matching upstream's own
// movie/show-only posture). Items Plex has no TMDB guid for are dropped, same as GetWatchlist.
// GET /library/sections/{sectionKey}/all?type=...&includeGuids=1&sort=addedAt:desc&addedAt>>=...
func (c *PlexServerClient) GetRecentlyAdded(ctx context.Context, sectionKey, mediaType string, addedAfter time.Time) ([]PlexServerItem, error) {
	var plexType string
	switch mediaType {
	case "movie":
		plexType = "1"
	case "show":
		plexType = "2"
	default:
		return nil, nil
	}

	var raw plexLibraryContentsResponse
	query := map[string]string{
		"type":                   plexType,
		"includeGuids":           "1",
		"sort":                   "addedAt:desc",
		"addedAt>>":              strconv.FormatInt(addedAfter.Unix(), 10),
		"X-Plex-Container-Start": "0",
		"X-Plex-Container-Size":  "100",
	}
	if err := c.get(ctx, "/library/sections/"+sectionKey+"/all", query, &raw); err != nil {
		return nil, err
	}

	items := make([]PlexServerItem, 0, len(raw.MediaContainer.Metadata))
	for _, raw := range raw.MediaContainer.Metadata {
		item := PlexServerItem{RatingKey: raw.RatingKey, Type: raw.Type, Title: raw.Title, AddedAt: time.Unix(raw.AddedAt, 0)}
		for _, guid := range raw.Guid {
			if id, ok := strings.CutPrefix(guid.ID, "tmdb://"); ok {
				item.TMDBID, _ = strconv.Atoi(id)
			}
		}
		if item.TMDBID == 0 {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}
