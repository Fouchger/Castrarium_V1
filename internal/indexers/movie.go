// The movie search of the Torznab/Newznab client.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Indexers/Newznab/NewznabRequestGenerator.cs and
// Torznab/TorznabRssParser.cs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package indexers

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// MovieQuery is the movie being searched for. ImdbID is "tt…", or "".
type MovieQuery struct {
	Title  string
	Year   int
	ImdbID string
	TmdbID int
}

// Text is the query for an indexer that cannot search by id.
func (q MovieQuery) Text() string {
	if q.Year > 0 {
		return q.Title + " " + strconv.Itoa(q.Year)
	}
	return q.Title
}

type movieCaps struct {
	XMLName xml.Name `xml:"caps"`
	Movie   struct {
		Available string `xml:"available,attr"`
		Params    string `xml:"supportedParams,attr"`
	} `xml:"searching>movie-search"`
}

// movieIDParams are the id parameters of a t=movie search the indexer
// supports for q; none if it cannot say.
func movieIDParams(ctx context.Context, t Target, q MovieQuery) map[string]string {
	u, err := t.endpoint()
	if err != nil {
		return nil
	}
	v := u.Query()
	v.Set("t", "caps")
	if t.APIKey != "" {
		v.Set("apikey", t.APIKey)
	}
	u.RawQuery = v.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil
	}
	client, err := t.client()
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var caps movieCaps
	if resp.StatusCode != http.StatusOK || xml.NewDecoder(resp.Body).Decode(&caps) != nil || caps.Movie.Available != "yes" {
		return nil
	}
	supported := strings.Split(caps.Movie.Params, ",")
	out := map[string]string{}
	if q.TmdbID > 0 && slices.Contains(supported, "tmdbid") {
		out["tmdbid"] = strconv.Itoa(q.TmdbID)
	}
	if id := strings.TrimPrefix(q.ImdbID, "tt"); id != "" && slices.Contains(supported, "imdbid") {
		out["imdbid"] = id
	}
	return out
}

// SearchMovie searches by IMDb and TMDb id where the indexer supports it, as
// Radarr does, and by "title year" otherwise or when the ids find nothing.
func SearchMovie(ctx context.Context, t Target, q MovieQuery) ([]Release, error) {
	if ids := movieIDParams(ctx, t, q); len(ids) > 0 {
		releases, err := search(ctx, t, "movie", ids, nil)
		if err != nil {
			return nil, fmt.Errorf("searching by id: %w", err)
		}
		if len(releases) > 0 {
			return releases, nil
		}
	}
	return Search(ctx, t, q.Text(), nil)
}
