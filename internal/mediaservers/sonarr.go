// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// files server/api/servarr/base.ts and server/api/servarr/sonarr.ts, commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: same posture as radarr.go -- a thin HTTP *client* to the user's own,
// separately-run Sonarr, not Castrarium becoming Sonarr (see docs/project-board.md's "V1 scope"
// section; do not confuse this with the TV Series milestone, #9). Only what #43/#44 need is
// ported: quality/language profiles, root folders, series lookup by TVDB id, and adding a
// series with specific seasons monitored. Dropped (tracked gaps): the queue endpoint,
// tag create/rename, and upstream's episode-level re-monitoring step on update (getEpisodes +
// monitorEpisodes to re-monitor individual episodes within an already-requested season) -- this
// client's AddSeries sets season-level monitoring only; per-episode gaps within an update are a
// follow-up, not silently dropped.
package mediaservers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// SonarrQualityProfile is one quality profile configured on a Sonarr instance.
type SonarrQualityProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// SonarrLanguageProfile is one language profile configured on a Sonarr instance.
type SonarrLanguageProfile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// SonarrRootFolder is one root folder configured on a Sonarr instance.
type SonarrRootFolder struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

// SonarrTag is one tag configured on a Sonarr instance -- see RadarrTag's own doc comment (#266,
// server/api/servarr/base.ts's getTags, shared by Radarr and Sonarr).
type SonarrTag struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// SonarrSeasonStatistics is Sonarr's own per-season episode-file-count summary -- #299's library
// sync reads EpisodeFileCount/TotalEpisodeCount directly off this instead of making a separate
// TMDB call to learn a season's episode count.
type SonarrSeasonStatistics struct {
	EpisodeFileCount  int `json:"episodeFileCount"`
	TotalEpisodeCount int `json:"totalEpisodeCount"`
}

// SonarrSeason is one season's monitoring state within a SonarrSeries. Statistics is omitted
// (zero value) on a lookup-only result (e.g. GetSeriesByTVDBID for a series not yet added) --
// Sonarr only returns it for a series actually in the library.
type SonarrSeason struct {
	SeasonNumber int                    `json:"seasonNumber"`
	Monitored    bool                   `json:"monitored"`
	Statistics   SonarrSeasonStatistics `json:"statistics"`
}

// SonarrSeries is Sonarr's own record of a series, whether or not it's actually in its library
// yet (a lookup-only result has ID 0).
type SonarrSeries struct {
	ID               int64          `json:"id"`
	Title            string         `json:"title"`
	TVDBID           int64          `json:"tvdbId"`
	TitleSlug        string         `json:"titleSlug"`
	QualityProfileID int64          `json:"qualityProfileId"`
	Seasons          []SonarrSeason `json:"seasons"`
	Tags             []int64        `json:"tags"`
	// Monitored (#299) is the series-level monitor flag -- a season can only report "processing"
	// (monitored, zero files) if the series itself is monitored too.
	Monitored bool `json:"monitored"`
}

// AddSeriesOptions configures SonarrClient.AddSeries.
type AddSeriesOptions struct {
	Title             string
	TVDBID            int64
	QualityProfileID  int64
	LanguageProfileID *int64
	Seasons           []int // which season numbers to monitor/request
	SeasonFolder      bool
	RootFolderPath    string
	SeriesType        string
	Tags              []int64
	Monitored         bool
	SearchNow         bool
}

// SonarrClient talks to a single, already-configured external Sonarr instance. Castrarium never
// bundles or forks Sonarr itself -- this only ever talks to the API surface Sonarr publishes.
type SonarrClient struct {
	baseURL    string
	apiKey     string
	httpClient *httpDoer
}

// NewSonarrClient builds a SonarrClient against baseURL (scheme://host:port[/urlBase], fully
// formed by the caller -- see ServerConfig.BaseURL in server.go), authenticating with apiKey.
func NewSonarrClient(baseURL, apiKey string) *SonarrClient {
	return &SonarrClient{baseURL: baseURL, apiKey: apiKey, httpClient: newHTTPDoer()}
}

// GetSystemStatus confirms the instance is reachable and the API key is valid -- used as the
// connection test (#43's acceptance criterion), and for nothing else.
// GET /api/v3/system/status.
func (c *SonarrClient) GetSystemStatus(ctx context.Context) error {
	_, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/system/status", c.apiKey)
	return err
}

// GetQualityProfiles lists the instance's configured quality profiles.
// GET /api/v3/qualityProfile.
func (c *SonarrClient) GetQualityProfiles(ctx context.Context) ([]SonarrQualityProfile, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/qualityProfile", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting sonarr quality profiles: %w", err)
	}
	var profiles []SonarrQualityProfile
	if err := json.Unmarshal(body, &profiles); err != nil {
		return nil, fmt.Errorf("decoding sonarr quality profiles: %w", err)
	}
	return profiles, nil
}

// GetLanguageProfiles lists the instance's configured language profiles.
// GET /api/v3/languageprofile.
func (c *SonarrClient) GetLanguageProfiles(ctx context.Context) ([]SonarrLanguageProfile, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/languageprofile", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting sonarr language profiles: %w", err)
	}
	var profiles []SonarrLanguageProfile
	if err := json.Unmarshal(body, &profiles); err != nil {
		return nil, fmt.Errorf("decoding sonarr language profiles: %w", err)
	}
	return profiles, nil
}

// GetRootFolders lists the instance's configured root folders.
// GET /api/v3/rootfolder.
func (c *SonarrClient) GetRootFolders(ctx context.Context) ([]SonarrRootFolder, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/rootfolder", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting sonarr root folders: %w", err)
	}
	var folders []SonarrRootFolder
	if err := json.Unmarshal(body, &folders); err != nil {
		return nil, fmt.Errorf("decoding sonarr root folders: %w", err)
	}
	return folders, nil
}

// GetTags lists the instance's configured tags (#266). GET /api/v3/tag.
func (c *SonarrClient) GetTags(ctx context.Context) ([]SonarrTag, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/tag", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("getting sonarr tags: %w", err)
	}
	var tags []SonarrTag
	if err := json.Unmarshal(body, &tags); err != nil {
		return nil, fmt.Errorf("decoding sonarr tags: %w", err)
	}
	return tags, nil
}

// CreateTag creates a new tag on the instance (#297, "Tag Requests"). POST /api/v3/tag.
func (c *SonarrClient) CreateTag(ctx context.Context, label string) (*SonarrTag, error) {
	body, err := c.httpClient.post(ctx, c.baseURL, "/api/v3/tag", c.apiKey, map[string]any{"label": label})
	if err != nil {
		return nil, fmt.Errorf("creating sonarr tag: %w", err)
	}
	var tag SonarrTag
	if err := json.Unmarshal(body, &tag); err != nil {
		return nil, fmt.Errorf("decoding sonarr create-tag response: %w", err)
	}
	return &tag, nil
}

// GetSeriesByTVDBID looks up a series by its TVDB id, whether or not it's already in Sonarr's
// own library -- matching upstream's getSeriesByTvdbId (the /series/lookup "term=tvdb:<id>"
// search). GET /api/v3/series/lookup?term=tvdb:<id>.
func (c *SonarrClient) GetSeriesByTVDBID(ctx context.Context, tvdbID int64) (*SonarrSeries, error) {
	path := "/api/v3/series/lookup?" + url.Values{"term": {fmt.Sprintf("tvdb:%d", tvdbID)}}.Encode()
	body, err := c.httpClient.get(ctx, c.baseURL, path, c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("looking up sonarr series by tvdb id: %w", err)
	}
	var series []SonarrSeries
	if err := json.Unmarshal(body, &series); err != nil {
		return nil, fmt.Errorf("decoding sonarr series lookup: %w", err)
	}
	if len(series) == 0 {
		return nil, fmt.Errorf("series not found")
	}
	return &series[0], nil
}

// GetAllSeries lists every series currently in Sonarr's library, with per-season episode-file
// statistics -- matching upstream's own getSeries. Used by #299's library sync, not by the
// request-creation path (which looks up one series at a time via GetSeriesByTVDBID instead).
// GET /api/v3/series.
func (c *SonarrClient) GetAllSeries(ctx context.Context) ([]SonarrSeries, error) {
	body, err := c.httpClient.get(ctx, c.baseURL, "/api/v3/series", c.apiKey)
	if err != nil {
		return nil, fmt.Errorf("listing sonarr series: %w", err)
	}
	var series []SonarrSeries
	if err := json.Unmarshal(body, &series); err != nil {
		return nil, fmt.Errorf("decoding sonarr series list: %w", err)
	}
	return series, nil
}

// AddSeries adds a series to Sonarr's library with the requested seasons monitored (triggering
// a search if options.SearchNow), or merges the requested seasons into an existing entry's
// monitoring if it's already in the library -- matching upstream's update-in-place behavior for
// an already-added series. POST /api/v3/series (add) or PUT /api/v3/series (merge seasons into
// an existing entry).
func (c *SonarrClient) AddSeries(ctx context.Context, opts AddSeriesOptions) (*SonarrSeries, error) {
	existing, err := c.GetSeriesByTVDBID(ctx, opts.TVDBID)
	if err != nil {
		return nil, err
	}

	seasons := buildSeasonList(opts.Seasons, existing.Seasons)

	if existing.ID != 0 {
		payload := map[string]any{
			"id":               existing.ID,
			"title":            existing.Title,
			"tvdbId":           existing.TVDBID,
			"titleSlug":        existing.TitleSlug,
			"qualityProfileId": existing.QualityProfileID,
			"seasons":          seasons,
			"tags":             mergeTags(existing.Tags, opts.Tags),
			"monitored":        true,
		}
		body, err := c.httpClient.put(ctx, c.baseURL, "/api/v3/series", c.apiKey, payload)
		if err != nil {
			return nil, fmt.Errorf("updating series in sonarr: %w", err)
		}
		var series SonarrSeries
		if err := json.Unmarshal(body, &series); err != nil {
			return nil, fmt.Errorf("decoding sonarr series update: %w", err)
		}
		return &series, nil
	}

	payload := map[string]any{
		"tvdbId":            opts.TVDBID,
		"title":             opts.Title,
		"qualityProfileId":  opts.QualityProfileID,
		"languageProfileId": opts.LanguageProfileID,
		"seasons":           seasons,
		"tags":              opts.Tags,
		"seasonFolder":      opts.SeasonFolder,
		"monitored":         opts.Monitored,
		"rootFolderPath":    opts.RootFolderPath,
		"seriesType":        opts.SeriesType,
		"addOptions": map[string]any{
			"ignoreEpisodesWithFiles":  true,
			"searchForMissingEpisodes": opts.SearchNow,
		},
	}
	body, err := c.httpClient.post(ctx, c.baseURL, "/api/v3/series", c.apiKey, payload)
	if err != nil {
		return nil, fmt.Errorf("adding series to sonarr: %w", err)
	}
	var series SonarrSeries
	if err := json.Unmarshal(body, &series); err != nil {
		return nil, fmt.Errorf("decoding sonarr add-series response: %w", err)
	}
	return &series, nil
}

// DeleteSeries removes sonarrSeriesID from Sonarr's own library -- #164's "Remove from Sonarr"
// action. deleteFiles controls whether the series' downloaded files are deleted along with the
// library entry (false just un-tracks it, matching Sonarr's own default). Not a port -- same
// posture as RadarrClient.DeleteMovie: written directly against Sonarr's own public v3 API
// docs, not read from or transliterated against upstream Seerr's own equivalent this session.
// DELETE /api/v3/series/{id}?deleteFiles=.
func (c *SonarrClient) DeleteSeries(ctx context.Context, sonarrSeriesID int64, deleteFiles bool) error {
	path := fmt.Sprintf("/api/v3/series/%d?%s", sonarrSeriesID, url.Values{
		"deleteFiles": {strconv.FormatBool(deleteFiles)},
	}.Encode())
	return c.httpClient.delete(ctx, c.baseURL, path, c.apiKey)
}

// buildSeasonList matches upstream's buildSeasonList: mark every season in wantSeasons as
// monitored within existingSeasons (if any), or build a fresh monitored list from scratch.
func buildSeasonList(wantSeasons []int, existingSeasons []SonarrSeason) []SonarrSeason {
	want := make(map[int]bool, len(wantSeasons))
	for _, n := range wantSeasons {
		want[n] = true
	}

	if len(existingSeasons) > 0 {
		result := make([]SonarrSeason, len(existingSeasons))
		for i, s := range existingSeasons {
			result[i] = s
			if want[s.SeasonNumber] {
				result[i].Monitored = true
			}
		}
		return result
	}

	result := make([]SonarrSeason, 0, len(wantSeasons))
	for _, n := range wantSeasons {
		result = append(result, SonarrSeason{SeasonNumber: n, Monitored: true})
	}
	return result
}

func mergeTags(existing, additional []int64) []int64 {
	seen := make(map[int64]bool, len(existing)+len(additional))
	merged := make([]int64, 0, len(existing)+len(additional))
	for _, t := range append(existing, additional...) {
		if !seen[t] {
			seen[t] = true
			merged = append(merged, t)
		}
	}
	return merged
}
