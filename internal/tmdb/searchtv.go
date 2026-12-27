package tmdb

import "net/url"

// SearchTV searches series only, optionally narrowed to a first-air year
// (0 for any) and in a metadata language ("" for the default).
func SearchTV(query string, year int, language string) (PageResult, error) {
	params := url.Values{"query": {query}}
	if year > 0 {
		params.Set("first_air_date_year", itoa(year))
	}
	if language != "" {
		params.Set("language", language)
	}
	sr, err := get("/search/tv", params)
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "tv"), nil
}
