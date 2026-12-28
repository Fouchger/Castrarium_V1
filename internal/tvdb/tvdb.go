// Package tvdb is a minimal client for TheTVDB v4 API
// (https://api4.thetvdb.com/v4), used as an alternate series/anime metadata
// source selectable via Settings -> Metadata Providers (see
// internal/settingsapi's MetadataSettings). It only covers what that feature
// needs: logging in, and fetching a series' season/episode list to replace
// TMDB's own season data — TheTVDB often has more accurate episode counts
// and numbering for anime than TMDB. The Go equivalent of upstream's
// server/api/tvdb.
package tvdb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// baseURL is changed by tests.
var baseURL = "https://api4.thetvdb.com/v4"

const (
	// apiKey is TheTVDB's public v4 API key, the same one Seerr/Overseerr
	// ship in their open-source client — not a secret credential.
	apiKey          = "d00d9ecb-a9d0-4860-958a-74b14a041405"
	defaultLanguage = "eng"
)

var httpClient = &http.Client{Timeout: 20 * time.Second}

var (
	mu    sync.Mutex
	token string
)

type loginResponse struct {
	Data struct {
		Token string `json:"token"`
	} `json:"data"`
}

func login() (string, error) {
	body, _ := json.Marshal(map[string]string{"apiKey": apiKey})
	resp, err := httpClient.Post(baseURL+"/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("tvdb login: status %d", resp.StatusCode)
	}
	var out loginResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	mu.Lock()
	token = out.Data.Token
	mu.Unlock()
	return out.Data.Token, nil
}

// Test logs in to confirm the TVDB API is reachable, the Go equivalent of
// upstream's Tvdb.test(), used by the metadata-provider settings page's
// "Test" button.
func Test() error {
	_, err := login()
	return err
}

func getToken() (string, error) {
	mu.Lock()
	t := token
	mu.Unlock()
	if t != "" {
		return t, nil
	}
	return login()
}

// authedGet performs a GET with the cached bearer token, logging in again
// once if the token has expired (TVDB returns 401).
func authedGet(path string, query url.Values) (*http.Response, error) {
	t, err := getToken()
	if err != nil {
		return nil, err
	}
	u := baseURL + path
	if query != nil {
		u += "?" + query.Encode()
	}
	do := func(tok string) (*http.Response, error) {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		return httpClient.Do(req)
	}
	resp, err := do(t)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		t, err = login()
		if err != nil {
			return nil, err
		}
		return do(t)
	}
	return resp, nil
}

type rawSeason struct {
	ID     int `json:"id"`
	Number int `json:"number"`
	Type   struct {
		Type string `json:"type"`
	} `json:"type"`
}

type rawEpisode struct {
	ID           int    `json:"id"`
	SeasonNumber int    `json:"seasonNumber"`
	Number       int    `json:"number"`
	Name         string `json:"name"`
	Overview     string `json:"overview"`
	Aired        string `json:"aired"`
	Image        string `json:"image"`
	// AbsoluteNumber counts across seasons, 0 when TVDB has none.
	AbsoluteNumber int `json:"absoluteNumber"`
}

type rawSeriesExtended struct {
	Data struct {
		ID       int          `json:"id"`
		Seasons  []rawSeason  `json:"seasons"`
		Episodes []rawEpisode `json:"episodes"`
	} `json:"data"`
}

// Season mirrors just enough of tmdb.Season to replace TMDB's own season
// list with TVDB-sourced episode counts — the Go equivalent of upstream's
// Tvdb.processSeasons (which likewise drops name/poster/overview, since
// TVDB's extended-series response doesn't carry per-season artwork text).
type Season struct {
	ID           int
	SeasonNumber int
	EpisodeCount int
}

// GetSeasons fetches a series' season list (with episode counts) from TVDB
// by its TVDB id, keeping only "official" seasons — the Go equivalent of
// upstream's Tvdb.enrichTmdbShowWithTvdbData/processSeasons.
func GetSeasons(tvdbID int) ([]Season, error) {
	resp, err := authedGet(fmt.Sprintf("/series/%d/extended", tvdbID), url.Values{
		"meta":  {"episodes"},
		"short": {"true"},
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tvdb series %d: status %d", tvdbID, resp.StatusCode)
	}
	var raw rawSeriesExtended
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	counts := map[int]int{}
	for _, e := range raw.Data.Episodes {
		counts[e.SeasonNumber]++
	}

	var out []Season
	for _, s := range raw.Data.Seasons {
		if s.Type.Type != "official" {
			continue
		}
		out = append(out, Season{ID: raw.Data.ID, SeasonNumber: s.Number, EpisodeCount: counts[s.Number]})
	}
	return out, nil
}

// Episode mirrors tmdb.Episode's shape so callers can swap providers freely.
type Episode struct {
	ID             int
	SeasonNumber   int
	EpisodeNumber  int
	AbsoluteNumber int
	Name           string
	Overview       string
	AirDate        string
	StillPath      string
}

type episodesPage struct {
	Data struct {
		Episodes []rawEpisode `json:"episodes"`
	} `json:"data"`
	Links struct {
		Next string `json:"next,omitempty"`
	} `json:"links"`
}

// GetEpisodes fetches every episode of a series, in TVDB's default order, by paginating through its list, the Go
// equivalent of upstream's Tvdb.getSeasonWithTranslation -- simplified to always request English ("eng", TVDB's
// baseline language), since this rewrite's season endpoint doesn't negotiate a per-request locale (see
// tmdb.GetTvSeasonDetails). Name is "" where TVDB has none.
func GetEpisodes(tvdbID int) ([]Episode, error) {
	var all []rawEpisode
	// Limit to 50 pages (500 items each) to avoid an unbounded loop, same
	// cap as upstream.
	for page := 0; page < 50; page++ {
		resp, err := authedGet(fmt.Sprintf("/series/%d/episodes/default/%s", tvdbID, defaultLanguage), url.Values{
			"page": {strconv.Itoa(page)},
		})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			return nil, fmt.Errorf("tvdb series %d episodes: status %d", tvdbID, resp.StatusCode)
		}
		var out episodesPage
		err = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		all = append(all, out.Data.Episodes...)
		if out.Links.Next == "" || len(out.Data.Episodes) == 0 {
			break
		}
	}

	episodes := make([]Episode, 0, len(all))
	for _, e := range all {
		stillPath := e.Image
		if stillPath != "" && !strings.HasPrefix(stillPath, "https://") {
			stillPath = "https://artworks.thetvdb.com" + stillPath
		}
		episodes = append(episodes, Episode{
			ID: e.ID, SeasonNumber: e.SeasonNumber, EpisodeNumber: e.Number, AbsoluteNumber: e.AbsoluteNumber,
			Name: e.Name, Overview: e.Overview, AirDate: e.Aired, StillPath: stillPath,
		})
	}
	return episodes, nil
}

// GetSeasonEpisodes is one season of GetEpisodes, with a name for every episode.
func GetSeasonEpisodes(tvdbID, seasonNumber int) ([]Episode, error) {
	all, err := GetEpisodes(tvdbID)
	if err != nil {
		return nil, err
	}
	var episodes []Episode
	for i, e := range all {
		if e.SeasonNumber != seasonNumber {
			continue
		}
		if e.Name == "" {
			e.Name = fmt.Sprintf("Episode %d", i+1)
		}
		episodes = append(episodes, e)
	}
	return episodes, nil
}
