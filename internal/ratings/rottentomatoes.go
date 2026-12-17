// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/api/rating/rottentomatoes.ts, commit 18a90b4ed962cc56abc9087e305da5c18a3c7275
// (read in full this session -- note: a newer commit than this project's usual pinned
// a60e1da, re-verified for #124). Originally licensed under MIT.
// Ported/modified on 2026-12-17. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// This is a best-effort API, carried forward verbatim from upstream's own comment: "The Rotten
// Tomatoes API is technically private and getting access costs money/requires approval. They do,
// however, have a 'public' api that they use to request the data on their own site. We use this
// to get ratings for movies/tv shows. Unfortunately, we need to do it by searching for the movie
// name, so it's not always accurate." Used only as a fallback when no OMDB API key is configured
// (ratings.go/service.go), not the default path OMDB is.
//
// Modifications: translated from TypeScript to Go; the fuzzy-match scoring algorithm (t_score/
// y_score/extra_score/score/best, and all four tunable constants below) is ported with the same
// values, to preserve upstream's actual matching behavior rather than reinventing it; Jaro
// similarity itself is implemented separately (jaro.go) since Go has no equivalent of upstream's
// wink-jaro-distance dependency, not because the algorithm differs.
package ratings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	rtAlgoliaBaseURL       = "https://79frdp12pn-dsn.algolia.net/1/indexes/*"
	rtAlgoliaAgent         = "Algolia%20for%20JavaScript%20(4.14.3)%3B%20Browser%20(lite)"
	rtAlgoliaAPIKey        = "175588f6e5f8319b27702e4cc4013561"
	rtAlgoliaAppID         = "79FRDP12PN"
	rtInexactTitleFactor   = 0.25
	rtAlternateTitleFactor = 0.8
	rtPerYearPenalty       = 0.4
	rtMinimumScore         = 0.175
)

var rtNonAlphanumeric = regexp.MustCompile(`[^\p{L}\p{N} ]`)
var rtLeadingThe = regexp.MustCompile(`(?i)\bthe\b ?`)

type rtRatingsRaw struct {
	AudienceScore  int  `json:"audienceScore"`
	CriticsScore   int  `json:"criticsScore"`
	CertifiedFresh bool `json:"certifiedFresh"`
}

type rtAlgoliaHit struct {
	Title          string        `json:"title"`
	Titles         []string      `json:"titles"`
	AKA            []string      `json:"aka"`
	ReleaseYear    int           `json:"releaseYear"`
	Vanity         string        `json:"vanity"`
	RottenTomatoes *rtRatingsRaw `json:"rottenTomatoes"`
}

type rtAlgoliaSearchResponse struct {
	Results []struct {
		Hits  []rtAlgoliaHit `json:"hits"`
		Index string         `json:"index"`
	} `json:"results"`
}

// RottenTomatoesClient is the fallback RT ratings source (internal/ratings.Service uses it only
// when no OMDB key is configured).
type RottenTomatoesClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewRottenTomatoesClient builds a RottenTomatoesClient against the real Algolia endpoint.
func NewRottenTomatoesClient() *RottenTomatoesClient {
	return NewRottenTomatoesClientWithBaseURL(rtAlgoliaBaseURL)
}

// NewRottenTomatoesClientWithBaseURL builds a RottenTomatoesClient against baseURL -- for tests,
// pointing at a fake Algolia endpoint (httptest.Server) instead of the real one.
func NewRottenTomatoesClientWithBaseURL(baseURL string) *RottenTomatoesClient {
	return &RottenTomatoesClient{baseURL: baseURL, httpClient: http.DefaultClient}
}

// GetMovieRatings searches for name (released in year) among RT's movie index. Returns (nil,
// nil) -- not an error -- when no sufficiently confident match is found.
func (c *RottenTomatoesClient) GetMovieRatings(ctx context.Context, name string, year int) (*RTRating, error) {
	hit, err := c.search(ctx, `isEmsSearchable=1 AND type:"movie"`, rtLeadingThe.ReplaceAllString(name, ""), name, year)
	if err != nil {
		return nil, fmt.Errorf("rt api: failed to retrieve movie ratings: %w", err)
	}
	if hit == nil || hit.RottenTomatoes == nil {
		return nil, nil
	}
	criticsRating := "Rotten"
	if hit.RottenTomatoes.CriticsScore >= 60 {
		criticsRating = "Fresh"
	}
	if hit.RottenTomatoes.CertifiedFresh {
		criticsRating = "Certified Fresh"
	}
	audienceRating := "Spilled"
	if hit.RottenTomatoes.AudienceScore >= 60 {
		audienceRating = "Upright"
	}
	return &RTRating{
		Title: hit.Title, URL: "https://www.rottentomatoes.com/m/" + hit.Vanity,
		CriticsRating: criticsRating, CriticsScore: hit.RottenTomatoes.CriticsScore,
		AudienceRating: audienceRating, AudienceScore: hit.RottenTomatoes.AudienceScore,
	}, nil
}

// GetTVRatings searches for name (first aired in year, optional) among RT's TV index. Returns
// (nil, nil) -- not an error -- when no sufficiently confident match is found.
func (c *RottenTomatoesClient) GetTVRatings(ctx context.Context, name string, year int) (*RTRating, error) {
	hit, err := c.search(ctx, `isEmsSearchable=1 AND type:"tv"`, name, name, year)
	if err != nil {
		return nil, fmt.Errorf("rt api: failed to retrieve tv ratings: %w", err)
	}
	if hit == nil || hit.RottenTomatoes == nil {
		return nil, nil
	}
	criticsRating := "Rotten"
	if hit.RottenTomatoes.CriticsScore >= 60 {
		criticsRating = "Fresh"
	}
	audienceRating := "Spilled"
	if hit.RottenTomatoes.AudienceScore >= 60 {
		audienceRating = "Upright"
	}
	return &RTRating{
		Title: hit.Title, URL: "https://www.rottentomatoes.com/tv/" + hit.Vanity,
		CriticsRating: criticsRating, CriticsScore: hit.RottenTomatoes.CriticsScore,
		AudienceRating: audienceRating, AudienceScore: hit.RottenTomatoes.AudienceScore,
	}, nil
}

func (c *RottenTomatoesClient) search(ctx context.Context, filters, query, matchName string, year int) (*rtAlgoliaHit, error) {
	body, err := json.Marshal(map[string]any{
		"requests": []map[string]any{{
			"indexName": "content_rt",
			"query":     query,
			"params":    "filters=" + url.QueryEscape(filters) + "&hitsPerPage=20",
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("encoding request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/queries", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-algolia-agent", rtAlgoliaAgent)
	req.Header.Set("x-algolia-api-key", rtAlgoliaAPIKey)
	req.Header.Set("x-algolia-application-id", rtAlgoliaAppID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting rt api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rt api returned status %d", resp.StatusCode)
	}

	var data rtAlgoliaSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	var hits []rtAlgoliaHit
	for _, r := range data.Results {
		if r.Index == "content_rt" {
			hits = r.Hits
			break
		}
	}
	return rtBest(hits, matchName, year), nil
}

// rtNorm lowercases and strips non-alphanumeric characters (unicode-aware), for title comparison.
func rtNorm(s string) string {
	return rtNonAlphanumeric.ReplaceAllString(strings.ToLower(s), "")
}

// rtSimilarity scores how alike a and b are: 1 if exact, a quarter-Jaro-similarity otherwise.
func rtSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	return jaroSimilarity([]rune(a), []rune(b)) * rtInexactTitleFactor
}

// rtTitleScore is the best similarity between name and any of hit's titles (main, aka,
// alternates) -- a non-main title is penalized by rtAlternateTitleFactor.
func rtTitleScore(hit rtAlgoliaHit, name string) float64 {
	titles := append([]string{hit.Title}, hit.AKA...)
	titles = append(titles, hit.Titles...)
	best := 0.0
	for i, title := range titles {
		score := rtSimilarity(rtNorm(title), rtNorm(name))
		if i > 0 {
			score *= rtAlternateTitleFactor
		}
		if score > best {
			best = score
		}
	}
	return best
}

// rtYearScore scores a release-year difference: 0 -> 1.0, 1 -> 0.6, 2 -> 0.2, 3+ -> 0.0. No year
// given means no penalty.
func rtYearScore(hit rtAlgoliaHit, year int) float64 {
	if year == 0 {
		return 1
	}
	diff := hit.ReleaseYear - year
	if diff < 0 {
		diff = -diff
	}
	score := 1 - float64(diff)*rtPerYearPenalty
	if score < 0 {
		return 0
	}
	return score
}

// rtExtraScore halves the score for a hit with no ratings data at all.
func rtExtraScore(hit rtAlgoliaHit) float64 {
	if hit.RottenTomatoes != nil {
		return 1
	}
	return 0.5
}

func rtScore(hit rtAlgoliaHit, name string, year int) float64 {
	return rtTitleScore(hit, name) * rtYearScore(hit, year) * rtExtraScore(hit)
}

// rtBest returns the highest-scoring hit above rtMinimumScore, or nil if none qualifies.
func rtBest(hits []rtAlgoliaHit, name string, year int) *rtAlgoliaHit {
	type scored struct {
		score float64
		hit   rtAlgoliaHit
	}
	var candidates []scored
	for _, h := range hits {
		if s := rtScore(h, name, year); s > rtMinimumScore {
			candidates = append(candidates, scored{s, h})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	return &candidates[0].hit
}
