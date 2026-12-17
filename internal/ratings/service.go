package ratings

import "context"

// Service is #124's single ratings entry point: internal/media.Service calls GetMovieRatings/
// GetTVRatings and never touches OMDBClient/RottenTomatoesClient/IMDBRadarrProxyClient directly.
//
// Which source backs a given Service instance is decided once, at construction (NewService), not
// per call: with an OMDB API key configured, every lookup goes through OMDB (one official,
// documented call that returns both RT and IMDb data together). Without one, every lookup goes
// through the fallback scrapers instead (both sources, run and merged every time) -- never a
// per-title mix of the two within one deployment, which would be a confusing, inconsistent
// product behavior for no real benefit (OMDB returning no data for a specific, genuinely obscure
// title is an honest "no rating" result, not a signal to go try the scrapers for that one title).
type Service struct {
	omdb *OMDBClient
	rt   *RottenTomatoesClient
	imdb *IMDBRadarrProxyClient
}

// NewService builds a Service. With a non-empty omdbAPIKey, every lookup uses OMDB; otherwise
// every lookup uses the fallback scrapers (Go ports of real Seerr's own best-effort sources).
func NewService(omdbAPIKey string) *Service {
	if omdbAPIKey != "" {
		return &Service{omdb: NewOMDBClient(omdbAPIKey)}
	}
	return &Service{rt: NewRottenTomatoesClient(), imdb: NewIMDBRadarrProxyClient()}
}

// NewServiceWithOMDBBaseURL is NewService's OMDB path, pointed at baseURL instead of the real
// OMDB API -- for tests outside this package (e.g. internal/media's own), which can't reach
// Service's unexported fields the way this package's own service_test.go does.
func NewServiceWithOMDBBaseURL(baseURL, apiKey string) *Service {
	return &Service{omdb: NewOMDBClientWithBaseURL(baseURL, apiKey)}
}

// GetMovieRatings fetches name's (released in year) ratings. imdbID, if known, is used by both
// the OMDB path (a direct id lookup) and the fallback path's IMDb proxy lookup; name/year is
// used by the fallback path's RT fuzzy search (RT has no id-based lookup at all -- see
// rottentomatoes.go's own doc comment on why it's a fuzzy search in the first place). Either or
// both of Result's fields may be nil if that source has no data -- never an error for "no rating
// found," only for an actual request failure.
func (s *Service) GetMovieRatings(ctx context.Context, imdbID, name string, year int) (*Result, error) {
	if s.omdb != nil {
		return s.omdb.GetRatings(ctx, imdbID)
	}
	return s.fallback(ctx, imdbID, name, year, s.rt.GetMovieRatings)
}

// GetTVRatings is GetMovieRatings for a TV show.
func (s *Service) GetTVRatings(ctx context.Context, imdbID, name string, year int) (*Result, error) {
	if s.omdb != nil {
		return s.omdb.GetRatings(ctx, imdbID)
	}
	return s.fallback(ctx, imdbID, name, year, s.rt.GetTVRatings)
}

// fallback runs the RT fuzzy search (via rtLookup) and, if imdbID is known, the IMDb proxy
// lookup, merging whatever each one finds. A failure in either source is swallowed rather than
// failing the whole call -- both are explicitly best-effort, and one being briefly unreachable
// shouldn't hide the other's working result. The two run sequentially, not concurrently: this is
// a single detail-page load, not a hot path, and the added complexity of goroutines/error
// aggregation isn't worth it for two requests that each take well under a second.
func (s *Service) fallback(ctx context.Context, imdbID, name string, year int, rtLookup func(context.Context, string, int) (*RTRating, error)) (*Result, error) {
	rt, rtErr := rtLookup(ctx, name, year)

	var imdb *IMDBRating
	var imdbErr error
	if imdbID != "" {
		imdb, imdbErr = s.imdb.GetRatings(ctx, imdbID)
	}

	if rtErr != nil && imdbErr != nil {
		return nil, rtErr
	}
	if rt == nil && imdb == nil {
		return nil, nil
	}
	return &Result{RT: rt, IMDB: imdb}, nil
}
