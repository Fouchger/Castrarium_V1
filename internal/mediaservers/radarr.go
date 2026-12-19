// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// files server/api/servarr/base.ts and server/api/servarr/radarr.ts, commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: this is a thin HTTP *client* to the user's own, separately-run Radarr instance
// -- Castrarium talking to external Radarr, not Castrarium becoming Radarr (see
// docs/project-board.md's "V1 scope" section; do not confuse this with the Movies milestone,
// #8). Only what #43/#44 need is ported: quality profiles, root folders, movie lookup by TMDB
// id, and adding a movie. Dropped (tracked gaps, not silent drops, since nothing in Castrarium
// needs them yet): the queue endpoint (download progress display -- no such UI exists),
// tag create/rename (tag *assignment* on add is kept; managing the tag list itself is not),
// and the "movie exists but unmonitored -> re-monitor via PUT" branch upstream's addMovie takes
// -- this client's AddMovie returns the existing movie as-is in that case rather than updating
// it; a user can always re-monitor it directly in Radarr. The result-caching layer
// (node-cache, getRolling/removeCache) is dropped entirely -- an HTTP caching concern, not part
// of the API contract.
package mediaservers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// RadarrQualityProfile is one quality profile configured on a Radarr instance.
type RadarrQualityProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// RadarrRootFolder is one root folder configured on a Radarr instance.
type RadarrRootFolder struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

// RadarrTag is one tag configured on a Radarr instance -- #266, reversing this file's own
// earlier "tag list read dropped" note (server/api/servarr/base.ts's getTags, shared by Radarr
// and Sonarr, GET /tag -- read in full this session at commit
// 66153957142510de2e3a79012322ae67f95c824a): the Services tab's add-server form needs it to
// populate a real tag picker instead of having no tag field at all.
type RadarrTag struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// RadarrMovie is Radarr's own record of a movie, whether or not it's actually downloaded yet.
type RadarrMovie struct {
	ID               int64   `json:"id"`
	Title            string  `json:"title"`
	IsAvailable      bool    `json:"isAvailable"`
	Monitored        bool    `json:"monitored"`
	TMDBID           int64   `json:"tmdbId"`
	TitleSlug        string  `json:"titleSlug"`
	QualityProfileID int64   `json:"qualityProfileId"`
	HasFile          bool    `json:"hasFile"`
	Tags             []int64 `json:"tags"`
}

// AddMovieOptions configures RadarrClient.AddMovie.
type AddMovieOptions struct {
	Title               string
	TMDBID              int64
	Year                int
	QualityProfileID    int64
	RootFolderPath      string
	MinimumAvailability string
	Tags                []int64
	Monitored           bool
	SearchNow           bool
}

// RadarrClient talks to a single, already-configured external Radarr instance. Castrarium never
// bundles or forks Radarr itself -- this only ever talks to the API surface Radarr publishes.
type RadarrClient struct {
	baseURL    string
	apiKey     string
	httpClient *httpDoer
}

// NewRadarrClient builds a RadarrClient against baseURL (scheme://host:port[/urlBase], fully
// formed by the caller -- see ServerConfig.BaseURL in server.go), authenticating with apiKey.
func NewRadarrClient(baseURL, apiKey string) *RadarrClient {
	return &RadarrClient{baseURL: baseURL, apiKey: apiKey, httpClient: newHTTPDoer()}
}

// GetSystemStatus confirms the instance is reachable and the API key is valid -- used as the
// connection test (#43's acceptance criterion), and for nothing else.
// GET /api/v3/system/status.
func (c *RadarrClient) GetSystemStatus(ctx context.Context) error {
	_, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/system/status", c.apiKey)
	return err
}

// GetQualityProfiles lists the instance's configured quality profiles.
// GET /api/v3/qualityProfile.
func (c *RadarrClient) GetQualityProfiles(ctx context.Context) ([]RadarrQualityProfile, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/qualityProfile", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting radarr quality profiles: %w", err)
	}
	var profiles []RadarrQualityProfile
	if err := json.Unmarshal(body, &profiles); err != nil {
		return nil, fmt.Errorf("decoding radarr quality profiles: %w", err)
	}
	return profiles, nil
}

// GetRootFolders lists the instance's configured root folders.
// GET /api/v3/rootfolder.
func (c *RadarrClient) GetRootFolders(ctx context.Context) ([]RadarrRootFolder, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/rootfolder", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting radarr root folders: %w", err)
	}
	var folders []RadarrRootFolder
	if err := json.Unmarshal(body, &folders); err != nil {
		return nil, fmt.Errorf("decoding radarr root folders: %w", err)
	}
	return folders, nil
}

// GetTags lists the instance's configured tags (#266). GET /api/v3/tag.
func (c *RadarrClient) GetTags(ctx context.Context) ([]RadarrTag, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/tag", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting radarr tags: %w", err)
	}
	var tags []RadarrTag
	if err := json.Unmarshal(body, &tags); err != nil {
		return nil, fmt.Errorf("decoding radarr tags: %w", err)
	}
	return tags, nil
}

// CreateTag creates a new tag on the instance (#297, "Tag Requests" -- the requester's
// per-user tag, created the first time they have a request grabbed). POST /api/v3/tag.
func (c *RadarrClient) CreateTag(ctx context.Context, label string) (*RadarrTag, error) {
	body, err := c.httpClient.post(ctx, c.baseURL, "/api/v3/tag", c.apiKey, map[string]any{"label": label})
	if err != nil {
		return nil, fmt.Errorf("creating radarr tag: %w", err)
	}
	var tag RadarrTag
	if err := json.Unmarshal(body, &tag); err != nil {
		return nil, fmt.Errorf("decoding radarr create-tag response: %w", err)
	}
	return &tag, nil
}

// GetMovieByTMDBID looks up a movie by its TMDB id, whether or not it's already in Radarr's own
// library -- matching upstream's getMovieByTmdbId (the /movie/lookup "term=tmdb:<id>" search).
// GET /api/v3/movie/lookup?term=tmdb:<id>.
func (c *RadarrClient) GetMovieByTMDBID(ctx context.Context, tmdbID int64) (*RadarrMovie, error) {
	path := "/api/v3/movie/lookup?" + url.Values{"term": {fmt.Sprintf("tmdb:%d", tmdbID)}}.Encode()
	body, err := c.httpClient.get(ctx, c.baseURL, path, c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("looking up radarr movie by tmdb id: %w", err)
	}
	var movies []RadarrMovie
	if err := json.Unmarshal(body, &movies); err != nil {
		return nil, fmt.Errorf("decoding radarr movie lookup: %w", err)
	}
	if len(movies) == 0 {
		return nil, fmt.Errorf("movie not found")
	}
	return &movies[0], nil
}

// GetAllMovies lists every movie currently in Radarr's library -- matching upstream's own
// getMovies. Used by #299's library sync, not by the request-creation path (which looks up one
// movie at a time via GetMovieByTMDBID instead). GET /api/v3/movie.
func (c *RadarrClient) GetAllMovies(ctx context.Context) ([]RadarrMovie, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/movie", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("listing radarr movies: %w", err)
	}
	var movies []RadarrMovie
	if err := json.Unmarshal(body, &movies); err != nil {
		return nil, fmt.Errorf("decoding radarr movie list: %w", err)
	}
	return movies, nil
}

// AddMovie adds a movie to Radarr's library (triggering a search if options.SearchNow), or
// returns the existing entry unchanged if it's already in the library -- matching upstream's
// idempotent "already exists" short-circuit. See this file's doc comment for the one upstream
// branch (re-monitoring an existing-but-unmonitored movie) this deliberately doesn't replicate.
// POST /api/v3/movie.
func (c *RadarrClient) AddMovie(ctx context.Context, opts AddMovieOptions) (*RadarrMovie, error) {
	existing, err := c.GetMovieByTMDBID(ctx, opts.TMDBID)
	if err != nil {
		return nil, err
	}
	if existing.ID != 0 {
		return existing, nil
	}

	payload := map[string]any{
		"title":               opts.Title,
		"qualityProfileId":    opts.QualityProfileID,
		"titleSlug":           fmt.Sprintf("%d", opts.TMDBID),
		"minimumAvailability": opts.MinimumAvailability,
		"tmdbId":              opts.TMDBID,
		"year":                opts.Year,
		"rootFolderPath":      opts.RootFolderPath,
		"monitored":           opts.Monitored,
		"tags":                opts.Tags,
		"addOptions": map[string]any{
			"searchForMovie": opts.SearchNow,
		},
	}

	body, err := c.httpClient.post(ctx, c.baseURL, "/api/v3/movie", c.apiKey, payload)
	if err != nil {
		return nil, fmt.Errorf("adding movie to radarr: %w", err)
	}
	var movie RadarrMovie
	if err := json.Unmarshal(body, &movie); err != nil {
		return nil, fmt.Errorf("decoding radarr add-movie response: %w", err)
	}
	return &movie, nil
}

// DeleteMovie removes radarrMovieID from Radarr's own library -- #164's "Remove from Radarr"
// action. deleteFiles controls whether the movie's downloaded files are deleted along with the
// library entry (false just un-tracks it, matching Radarr's own default). Not a port -- this
// method's shape (the DELETE endpoint + its deleteFiles/addImportExclusion query params) is
// written directly against Radarr's own public v3 API docs, not read from or transliterated
// against upstream Seerr's own equivalent implementation this session (see this file's own
// NOTICE.md entry for what was actually verified against Seerr's source vs. not).
// DELETE /api/v3/movie/{id}?deleteFiles=&addImportExclusion=false.
func (c *RadarrClient) DeleteMovie(ctx context.Context, radarrMovieID int64, deleteFiles bool) error {
	path := fmt.Sprintf("/api/v3/movie/%d?%s", radarrMovieID, url.Values{
		"deleteFiles":        {strconv.FormatBool(deleteFiles)},
		"addImportExclusion": {"false"},
	}.Encode())
	return c.httpClient.delete(ctx, c.baseURL, path, c.apiKey)
}
