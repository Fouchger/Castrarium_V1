// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/api/rating/imdbRadarrProxy.ts, commit 18a90b4ed962cc56abc9087e305da5c18a3c7275
// (read in full this session -- note: a newer commit than this project's usual pinned
// a60e1da, re-verified for #124). Originally licensed under MIT.
// Ported/modified on 2026-12-17. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: translated from TypeScript to Go; only the fields this client actually reads
// (ImdbId, Title, MovieRatings.Imdb) are decoded, not the proxy's full ~30-field movie record;
// used only as a fallback when no OMDB API key is configured (ratings.go/service.go), not the
// default path OMDB is.
//
// This is a best-effort API: IMDb's own API is technically private and getting access costs
// money/requires approval. Radarr hosts a public proxy of it that's in use by all Radarr
// instances -- same upstream comment, carried forward here.
package ratings

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// DefaultIMDBRadarrProxyBaseURL is the real Radarr-hosted IMDb proxy, used in production.
const DefaultIMDBRadarrProxyBaseURL = "https://api.radarr.video/v1"

// IMDBRadarrProxyClient is the fallback IMDb ratings source (internal/ratings.Service uses it
// only when no OMDB key is configured).
type IMDBRadarrProxyClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewIMDBRadarrProxyClient builds an IMDBRadarrProxyClient against the real proxy.
func NewIMDBRadarrProxyClient() *IMDBRadarrProxyClient {
	return NewIMDBRadarrProxyClientWithBaseURL(DefaultIMDBRadarrProxyBaseURL)
}

// NewIMDBRadarrProxyClientWithBaseURL builds an IMDBRadarrProxyClient against baseURL -- for
// tests, pointing at a fake proxy (httptest.Server) instead of the real one.
func NewIMDBRadarrProxyClientWithBaseURL(baseURL string) *IMDBRadarrProxyClient {
	return &IMDBRadarrProxyClient{baseURL: baseURL, httpClient: http.DefaultClient}
}

type imdbRadarrProxyMovie struct {
	ImdbId       string `json:"ImdbId"`
	MovieRatings struct {
		Imdb struct {
			Count int     `json:"Count"`
			Value float64 `json:"Value"`
		} `json:"Imdb"`
	} `json:"MovieRatings"`
}

// GetRatings asks the proxy for imdbID's rating. Returns (nil, nil) -- not an error -- when the
// proxy has no entry for it.
func (c *IMDBRadarrProxyClient) GetRatings(ctx context.Context, imdbID string) (*IMDBRating, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/movie/imdb/"+imdbID, nil)
	if err != nil {
		return nil, fmt.Errorf("building imdb radarr proxy request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contacting imdb radarr proxy: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("imdb radarr proxy returned status %d", resp.StatusCode)
	}

	var movies []imdbRadarrProxyMovie
	if err := json.NewDecoder(resp.Body).Decode(&movies); err != nil {
		return nil, fmt.Errorf("decoding imdb radarr proxy response: %w", err)
	}

	if len(movies) == 0 || movies[0].ImdbId != imdbID || movies[0].MovieRatings.Imdb.Value == 0 {
		return nil, nil
	}

	return &IMDBRating{
		URL:       "https://www.imdb.com/title/" + imdbID,
		Score:     movies[0].MovieRatings.Imdb.Value,
		VoteCount: movies[0].MovieRatings.Imdb.Count,
	}, nil
}
