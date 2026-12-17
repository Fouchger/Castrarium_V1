// Original Castrarium work -- not a port. OMDB (omdbapi.com) is an official, documented
// third-party API (an admin-supplied free API key, same posture as CASTRARIUM_TMDB_API_KEY) --
// unlike rottentomatoes.go/imdb.go's own best-effort scrapers of undocumented private endpoints,
// this is the recommended, default ratings source (#124).
package ratings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// DefaultOMDBBaseURL is OMDB's real API host, used in production.
const DefaultOMDBBaseURL = "https://www.omdbapi.com"

// OMDBClient talks to OMDB's API using an admin-supplied key.
type OMDBClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewOMDBClient builds an OMDBClient against the real OMDB API.
func NewOMDBClient(apiKey string) *OMDBClient {
	return NewOMDBClientWithBaseURL(DefaultOMDBBaseURL, apiKey)
}

// NewOMDBClientWithBaseURL builds an OMDBClient against baseURL -- for tests, pointing at a fake
// OMDB (httptest.Server) instead of the real one.
func NewOMDBClientWithBaseURL(baseURL, apiKey string) *OMDBClient {
	return &OMDBClient{baseURL: baseURL, apiKey: apiKey, httpClient: http.DefaultClient}
}

type omdbResponse struct {
	Response   string `json:"Response"` // "True" or "False"
	Error      string `json:"Error"`
	ImdbRating string `json:"imdbRating"` // e.g. "8.3", or "N/A"
	ImdbVotes  string `json:"imdbVotes"`  // e.g. "2,500,000", or "N/A"
	ImdbID     string `json:"imdbID"`
	Ratings    []struct {
		Source string `json:"Source"`
		Value  string `json:"Value"` // "8.3/10", "94%", "80/100" depending on Source
	} `json:"Ratings"`
}

// GetRatings fetches imdbID's ratings. Returns (nil, nil) -- not an error -- when OMDB has no
// entry for imdbID at all (a genuinely missing title, same as an unrecognized id); an error is
// only for an actual request failure (network, bad API key, malformed response).
func (c *OMDBClient) GetRatings(ctx context.Context, imdbID string) (*Result, error) {
	params := url.Values{"apikey": {c.apiKey}, "i": {imdbID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("building omdb request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting omdb: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("omdb returned status %d", resp.StatusCode)
	}

	var raw omdbResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decoding omdb response: %w", err)
	}

	if raw.Response == "False" {
		return nil, nil
	}

	result := &Result{}

	if score, ok := parseOMDBDecimal(raw.ImdbRating); ok {
		result.IMDB = &IMDBRating{
			URL:       "https://www.imdb.com/title/" + raw.ImdbID,
			Score:     score,
			VoteCount: parseOMDBVoteCount(raw.ImdbVotes),
		}
	}

	for _, r := range raw.Ratings {
		if r.Source != "Rotten Tomatoes" {
			continue
		}
		if pct, ok := parseOMDBPercent(r.Value); ok {
			result.RT = &RTRating{CriticsScore: pct, CriticsRating: rtCriticsRating(pct)}
		}
	}

	if result.IMDB == nil && result.RT == nil {
		return nil, nil
	}
	return result, nil
}

func rtCriticsRating(score int) string {
	if score >= 60 {
		return "Fresh"
	}
	return "Rotten"
}

// parseOMDBDecimal parses OMDB's "8.3" (or "N/A") imdbRating field.
func parseOMDBDecimal(s string) (float64, bool) {
	if s == "" || s == "N/A" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// parseOMDBVoteCount parses OMDB's "2,500,000" (or "N/A") imdbVotes field.
func parseOMDBVoteCount(s string) int {
	if s == "" || s == "N/A" {
		return 0
	}
	v, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		return 0
	}
	return v
}

// parseOMDBPercent parses a Ratings entry's "94%" (or "N/A") Value for the Rotten Tomatoes
// source.
func parseOMDBPercent(s string) (int, bool) {
	s = strings.TrimSuffix(s, "%")
	if s == "" || s == "N/A" {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	return v, err == nil
}
