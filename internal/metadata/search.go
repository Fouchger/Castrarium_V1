// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/lib/search.ts and the GET /search handler in server/routes/search.ts, commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream's regexes use lookbehind assertions (e.g. `(?<=tmdb:)\d+`), which Go's
// RE2-based regexp package does not support -- rewritten as capturing groups (`tmdb:(\d+)`)
// instead, same matching behavior. Library-status enrichment (flagging results already in the
// library, via upstream's Media.getRelatedMedia) is explicitly out of scope here -- it depends on
// the Movies/TV Series milestones' own data model, which doesn't exist yet; this is exactly where
// upstream's own mapper draws the line too (enrichment happens in the route handler, not the
// mapper), so Search below stops at the same point deliberately, not by oversight.
package metadata

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var (
	tmdbProviderPattern = regexp.MustCompile(`tmdb:(\d+)`)
	imdbProviderPattern = regexp.MustCompile(`imdb:((?:tt|nm)\d+)`)
	tvdbProviderPattern = regexp.MustCompile(`tvdb:(\d+)`)
	yearProviderPattern = regexp.MustCompile(`year:(\d{4})`)
)

// Search is Castrarium's GET /search behavior: a plain-text query falls through to TMDB's
// combined multi-search, but a query containing one of four special forms (checked in this
// order, first match wins, matching upstream) instead does a direct, targeted lookup:
//
//   - "tmdb:<id>"     -- look up that id as a movie, TV show, and person (all three, in
//     parallel); keep whichever lookups actually resolve.
//   - "imdb:<tt|nm id>" -- resolve via TMDB's find-by-external-id, IMDb source.
//   - "tvdb:<id>"     -- same, TheTVDB source.
//   - "year:<yyyy>"   -- strip that substring out of the query and search movies/TV shows
//     (in parallel) restricted to that release year, using whatever query text remains.
func Search(ctx context.Context, client *TMDBClient, query string, page int, language string) (*SearchResponse, error) {
	lower := strings.ToLower(query)

	if m := tmdbProviderPattern.FindStringSubmatch(lower); m != nil {
		id, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("parsing tmdb id: %w", err)
		}
		return searchByTMDBID(ctx, client, id, language)
	}

	if m := imdbProviderPattern.FindStringSubmatch(lower); m != nil {
		return client.FindByExternalID(ctx, m[1], "imdb_id", language)
	}

	if m := tvdbProviderPattern.FindStringSubmatch(lower); m != nil {
		return client.FindByExternalID(ctx, m[1], "tvdb_id", language)
	}

	if m := yearProviderPattern.FindStringSubmatch(lower); m != nil {
		year, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("parsing year: %w", err)
		}
		remaining := strings.TrimSpace(yearProviderPattern.ReplaceAllString(query, ""))
		return searchByYear(ctx, client, remaining, year, language)
	}

	return client.SearchMulti(ctx, query, page, language)
}

// searchByTMDBID runs GetMovie/GetTVShow/GetPerson in parallel and keeps only the ones that
// resolve -- matching upstream's Promise.allSettled-then-filter-fulfilled behavior. A given TMDB
// id is normally only valid in one of the three namespaces, so in practice at most one of these
// three calls succeeds, but all three are attempted regardless, matching upstream exactly.
func searchByTMDBID(ctx context.Context, client *TMDBClient, id int, language string) (*SearchResponse, error) {
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results []SearchResult
	)

	lookups := []func(context.Context, int, string) (*SearchResult, error){
		client.GetMovie, client.GetTVShow, client.GetPerson,
	}

	wg.Add(len(lookups))
	for _, lookup := range lookups {
		go func(lookup func(context.Context, int, string) (*SearchResult, error)) {
			defer wg.Done()
			result, err := lookup(ctx, id, language)
			if err != nil {
				return // not fulfilled -- skip, matching upstream's filter
			}
			mu.Lock()
			results = append(results, *result)
			mu.Unlock()
		}(lookup)
	}
	wg.Wait()

	return &SearchResponse{Page: 1, TotalPages: 1, TotalResults: len(results), Results: results, Attribution: TMDBAttributionNotice}, nil
}

// searchByYear runs SearchMovies/SearchTVShows in parallel for the same query+year and
// concatenates their results, matching upstream.
func searchByYear(ctx context.Context, client *TMDBClient, query string, year int, language string) (*SearchResponse, error) {
	var movieResp, tvResp *SearchResponse
	var movieErr, tvErr error
	var wg sync.WaitGroup

	wg.Add(2)
	go func() {
		defer wg.Done()
		movieResp, movieErr = client.SearchMovies(ctx, query, 1, year, language)
	}()
	go func() {
		defer wg.Done()
		tvResp, tvErr = client.SearchTVShows(ctx, query, 1, year, language)
	}()
	wg.Wait()

	if movieErr != nil {
		return nil, movieErr
	}
	if tvErr != nil {
		return nil, tvErr
	}

	results := append(append([]SearchResult{}, movieResp.Results...), tvResp.Results...)
	return &SearchResponse{Page: 1, TotalPages: 1, TotalResults: len(results), Results: results, Attribution: TMDBAttributionNotice}, nil
}
