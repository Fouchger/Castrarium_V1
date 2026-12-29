// Package tmdb is a minimal client for TheMovieDB API covering the
// discover/trending/genre endpoints the Discover page needs.
package tmdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/Fouchger/Castrarium/internal/cache"
)

// apiKey is the same public, rate-limited TMDB API key embedded in Seerr's
// own open-source client (server/api/themoviedb/index.ts) — it ships in
// their public repo already, so reusing it here preserves 1:1 behavior.
const apiKey = "431a8708161bcd1f1fbe7536137e61ed"

// httpClient bounds every TMDB call.
var httpClient = &http.Client{Timeout: 20 * time.Second}

const baseURL = "https://api.themoviedb.org/3"

// Caches backing Settings > Jobs & Cache's Cache table — split by endpoint
// group rather than one shared cache so each row's stats mean something on
// their own (discover/trending/search churns constantly; a given movie or
// show's own details change far less often).
var (
	searchCache = cache.New("tmdb-search", "TheMovieDb Discover/Trending/Search", 10*time.Minute)
	movieCache  = cache.New("tmdb-movie", "TheMovieDb Movie Details", time.Hour)
	tvCache     = cache.New("tmdb-tv", "TheMovieDb TV Details", time.Hour)
)

// Result is a trimmed, unified shape covering the movie/tv result fields the
// Discover sliders need (mirrors server/models/Search.ts's MovieResult/TvResult).
type Result struct {
	ID               int      `json:"id"`
	MediaType        string   `json:"mediaType"`
	Title            string   `json:"title,omitempty"`
	Name             string   `json:"name,omitempty"`
	OriginalTitle    string   `json:"originalTitle,omitempty"`
	OriginalName     string   `json:"originalName,omitempty"`
	ReleaseDate      string   `json:"releaseDate,omitempty"`
	FirstAirDate     string   `json:"firstAirDate,omitempty"`
	PosterPath       string   `json:"posterPath,omitempty"`
	BackdropPath     string   `json:"backdropPath,omitempty"`
	Overview         string   `json:"overview"`
	VoteAverage      float64  `json:"voteAverage"`
	VoteCount        int      `json:"voteCount"`
	Popularity       float64  `json:"popularity"`
	GenreIDs         []int    `json:"genreIds"`
	OriginalLanguage string   `json:"originalLanguage"`
	OriginCountry    []string `json:"originCountry,omitempty"`
	Adult            bool     `json:"adult,omitempty"`
	Video            bool     `json:"video,omitempty"`
}

type rawResult struct {
	ID               int      `json:"id"`
	MediaType        string   `json:"media_type"`
	Title            string   `json:"title"`
	Name             string   `json:"name"`
	OriginalTitle    string   `json:"original_title"`
	OriginalName     string   `json:"original_name"`
	ReleaseDate      string   `json:"release_date"`
	FirstAirDate     string   `json:"first_air_date"`
	PosterPath       string   `json:"poster_path"`
	BackdropPath     string   `json:"backdrop_path"`
	Overview         string   `json:"overview"`
	VoteAverage      float64  `json:"vote_average"`
	VoteCount        int      `json:"vote_count"`
	Popularity       float64  `json:"popularity"`
	GenreIDs         []int    `json:"genre_ids"`
	OriginalLanguage string   `json:"original_language"`
	OriginCountry    []string `json:"origin_country"`
	Adult            bool     `json:"adult"`
	Video            bool     `json:"video"`
}

func (r rawResult) toResult(forceType string) Result {
	mt := r.MediaType
	if mt == "" {
		mt = forceType
	}
	out := Result{
		ID: r.ID, MediaType: mt, Overview: r.Overview, VoteAverage: r.VoteAverage,
		VoteCount: r.VoteCount, Popularity: r.Popularity, GenreIDs: r.GenreIDs,
		OriginalLanguage: r.OriginalLanguage, OriginCountry: r.OriginCountry,
		Adult: r.Adult, Video: r.Video, PosterPath: r.PosterPath, BackdropPath: r.BackdropPath,
	}
	if mt == "tv" {
		out.Name = r.Name
		out.OriginalName = r.OriginalName
		out.FirstAirDate = r.FirstAirDate
	} else {
		out.Title = r.Title
		out.OriginalTitle = r.OriginalTitle
		out.ReleaseDate = r.ReleaseDate
	}
	return out
}

type searchResponse struct {
	Page         int         `json:"page"`
	Results      []rawResult `json:"results"`
	TotalPages   int         `json:"total_pages"`
	TotalResults int         `json:"total_results"`
}

// PageResult is the paginated response shape for discover/trending endpoints.
type PageResult struct {
	Page         int      `json:"page"`
	Results      []Result `json:"results"`
	TotalPages   int      `json:"totalPages"`
	TotalResults int      `json:"totalResults"`
}

func get(path string, params url.Values) (*searchResponse, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("api_key", apiKey)
	key := path + "?" + params.Encode()
	return cache.Fetch(searchCache, key, func() (*searchResponse, error) {
		resp, err := httpClient.Get(baseURL + path + "?" + params.Encode())
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("tmdb %s: status %d", path, resp.StatusCode)
		}
		var out searchResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}
		return &out, nil
	})
}

func toPageResult(sr *searchResponse, forceType string) PageResult {
	results := make([]Result, 0, len(sr.Results))
	for _, r := range sr.Results {
		if r.MediaType == "person" {
			continue
		}
		results = append(results, r.toResult(forceType))
	}
	return PageResult{Page: sr.Page, Results: results, TotalPages: sr.TotalPages, TotalResults: sr.TotalResults}
}

// GetTrendingBackdrops returns the backdrop_path of this week's trending
// movies/TV shows (people excluded), mirroring GET /api/v1/backdrops.
func GetTrendingBackdrops() ([]string, error) {
	sr, err := get("/trending/all/week", nil)
	if err != nil {
		return nil, err
	}
	backdrops := make([]string, 0, len(sr.Results))
	for _, r := range sr.Results {
		if r.MediaType != "person" && r.BackdropPath != "" {
			backdrops = append(backdrops, r.BackdropPath)
		}
	}
	return backdrops, nil
}

// GetTrending mirrors GET /api/v1/discover/trending.
func GetTrending(page int) (PageResult, error) {
	sr, err := get("/trending/all/week", url.Values{"page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, ""), nil
}

// Search mirrors GET /api/v1/search (TMDB's /search/multi, person results
// excluded — same movie/tv-only trim ListView already applies to discover
// results).
func Search(query string, page int) (PageResult, error) {
	sr, err := get("/search/multi", url.Values{"query": {query}, "page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, ""), nil
}

// DiscoverOptions covers the subset of TMDB discover filters the ported
// Discover sliders use (sort_by, genre, studio/network, release-date bounds).
type DiscoverOptions struct {
	Page                 int
	SortBy               string // sort_by, e.g. "vote_average.desc"; defaults to "popularity.desc"
	Genre                string
	Studio               string // with_companies, movies only
	Network              string // with_networks, tv only
	DateGte              string // primary_release_date.gte / first_air_date.gte
	DateLte              string // primary_release_date.lte / first_air_date.lte
	Language             string // with_original_language
	Keywords             string
	ExcludeKeywords      string // without_keywords
	WatchRegion          string
	WatchProvide         string
	WithRuntimeGte       string
	WithRuntimeLte       string
	VoteAverageGte       string
	VoteAverageLte       string
	VoteCountGte         string
	VoteCountLte         string
	Status               string // with_status, tv only
	Certification        string
	CertificationGte     string
	CertificationLte     string
	CertificationCountry string
}

func (o DiscoverOptions) params() url.Values {
	sortBy := o.SortBy
	if sortBy == "" {
		sortBy = "popularity.desc"
	}
	v := url.Values{"sort_by": {sortBy}, "page": {itoa(o.Page)}}
	if o.Genre != "" {
		v.Set("with_genres", o.Genre)
	}
	if o.Language != "" {
		v.Set("with_original_language", o.Language)
	}
	if o.Keywords != "" {
		v.Set("with_keywords", o.Keywords)
	}
	if o.ExcludeKeywords != "" {
		v.Set("without_keywords", o.ExcludeKeywords)
	}
	if o.WatchRegion != "" {
		v.Set("watch_region", o.WatchRegion)
	}
	if o.WatchProvide != "" {
		v.Set("with_watch_providers", o.WatchProvide)
	}
	if o.WithRuntimeGte != "" {
		v.Set("with_runtime.gte", o.WithRuntimeGte)
	}
	if o.WithRuntimeLte != "" {
		v.Set("with_runtime.lte", o.WithRuntimeLte)
	}
	if o.VoteAverageGte != "" {
		v.Set("vote_average.gte", o.VoteAverageGte)
	}
	if o.VoteAverageLte != "" {
		v.Set("vote_average.lte", o.VoteAverageLte)
	}
	if o.VoteCountGte != "" {
		v.Set("vote_count.gte", o.VoteCountGte)
	}
	if o.VoteCountLte != "" {
		v.Set("vote_count.lte", o.VoteCountLte)
	}
	if o.Certification != "" {
		v.Set("certification", o.Certification)
	}
	if o.CertificationGte != "" {
		v.Set("certification.gte", o.CertificationGte)
	}
	if o.CertificationLte != "" {
		v.Set("certification.lte", o.CertificationLte)
	}
	if o.CertificationCountry != "" {
		v.Set("certification_country", o.CertificationCountry)
	}
	return v
}

// GetDiscoverMovies mirrors GET /api/v1/discover/movies.
func GetDiscoverMovies(o DiscoverOptions) (PageResult, error) {
	v := o.params()
	if o.Studio != "" {
		v.Set("with_companies", o.Studio)
	}
	if o.DateGte != "" {
		v.Set("primary_release_date.gte", o.DateGte)
	}
	if o.DateLte != "" {
		v.Set("primary_release_date.lte", o.DateLte)
	}
	sr, err := get("/discover/movie", v)
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "movie"), nil
}

// GetDiscoverTv mirrors GET /api/v1/discover/tv.
func GetDiscoverTv(o DiscoverOptions) (PageResult, error) {
	v := o.params()
	if o.Network != "" {
		v.Set("with_networks", o.Network)
	}
	if o.DateGte != "" {
		v.Set("first_air_date.gte", o.DateGte)
	}
	if o.DateLte != "" {
		v.Set("first_air_date.lte", o.DateLte)
	}
	if o.Status != "" {
		v.Set("with_status", o.Status)
	}
	sr, err := get("/discover/tv", v)
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "tv"), nil
}

type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type genreListResponse struct {
	Genres []Genre `json:"genres"`
}

func getGenres(path string) ([]Genre, error) {
	resp, err := httpClient.Get(baseURL + path + "?" + url.Values{"api_key": {apiKey}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out genreListResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Genres, nil
}

func GetMovieGenres() ([]Genre, error) { return getGenres("/genre/movie/list") }
func GetTvGenres() ([]Genre, error)    { return getGenres("/genre/tv/list") }

// GenreSliderItem mirrors GenreSliderItem in discoverInterfaces.ts.
type GenreSliderItem struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Backdrops []string `json:"backdrops"`
}

// GetGenreSlider fetches a sample of backdrops per genre, sorted by name,
// mirroring GET /api/v1/discover/genreslider/{movie,tv}.
func GetGenreSlider(mediaType string) ([]GenreSliderItem, error) {
	var genres []Genre
	var err error
	if mediaType == "tv" {
		genres, err = GetTvGenres()
	} else {
		genres, err = GetMovieGenres()
	}
	if err != nil {
		return nil, err
	}

	items := make([]GenreSliderItem, 0, len(genres))
	for _, g := range genres {
		var page PageResult
		var err error
		if mediaType == "tv" {
			page, err = GetDiscoverTv(DiscoverOptions{Page: 1, Genre: itoa(g.ID)})
		} else {
			page, err = GetDiscoverMovies(DiscoverOptions{Page: 1, Genre: itoa(g.ID)})
		}
		if err != nil {
			continue
		}
		backdrops := make([]string, 0, len(page.Results))
		for _, r := range page.Results {
			if r.BackdropPath != "" {
				backdrops = append(backdrops, r.BackdropPath)
			}
		}
		items = append(items, GenreSliderItem{ID: g.ID, Name: g.Name, Backdrops: backdrops})
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

type Season struct {
	ID           int    `json:"id"`
	SeasonNumber int    `json:"seasonNumber"`
	Name         string `json:"name"`
	EpisodeCount int    `json:"episodeCount"`
	PosterPath   string `json:"posterPath,omitempty"`
}

// Cast is a trimmed subset of TMDB's credits.cast entries, just enough for
// a detail page's cast preview.
type Cast struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Order       int    `json:"order"`
	ProfilePath string `json:"profilePath,omitempty"`
}

type rawCast struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Order       int    `json:"order"`
	ProfilePath string `json:"profile_path"`
}

// Crew is a trimmed subset of TMDB's credits.crew entries (director, writer,
// editor, etc. shown on a detail page).
type Crew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	Department  string `json:"department"`
	ProfilePath string `json:"profilePath,omitempty"`
}

type rawCrew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	Department  string `json:"department"`
	ProfilePath string `json:"profile_path"`
}

func toCrew(raw []rawCrew) []Crew {
	out := make([]Crew, 0, len(raw))
	for _, c := range raw {
		out = append(out, Crew{ID: c.ID, Name: c.Name, Job: c.Job, Department: c.Department, ProfilePath: c.ProfilePath})
	}
	return out
}

// Keyword mirrors TMDB's /movie(or tv)/{id}/keywords entries.
type Keyword struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Collection is the trimmed shape of TMDB's belongs_to_collection.
type Collection struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"posterPath,omitempty"`
	BackdropPath string `json:"backdropPath,omitempty"`
}

type rawCollection struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
	BackdropPath string `json:"backdrop_path"`
}

// ProductionCountry mirrors TMDB's production_countries entries.
type ProductionCountry struct {
	Iso31661 string `json:"iso_3166_1"`
	Name     string `json:"name"`
}

// WatchProvider is a trimmed shape of one TMDB watch/providers entry.
type WatchProvider struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logoPath,omitempty"`
}

type rawWatchProvider struct {
	ProviderID   int    `json:"provider_id"`
	ProviderName string `json:"provider_name"`
	LogoPath     string `json:"logo_path"`
}

func toWatchProviders(raw []rawWatchProvider) []WatchProvider {
	out := make([]WatchProvider, 0, len(raw))
	for _, p := range raw {
		out = append(out, WatchProvider{ID: p.ProviderID, Name: p.ProviderName, LogoPath: p.LogoPath})
	}
	return out
}

// discoverRegion is the fixed default region used to pick a certification
// and watch-provider list, matching upstream's "US" fallback — this rewrite
// has no per-user region setting yet.
const discoverRegion = "US"

type rawVideo struct {
	Key  string `json:"key"`
	Site string `json:"site"`
	Type string `json:"type"`
}

type rawVideos struct {
	Results []rawVideo `json:"results"`
}

func trailerKey(v rawVideos) string {
	for _, video := range v.Results {
		if video.Site == "YouTube" && video.Type == "Trailer" {
			return video.Key
		}
	}
	return ""
}

// MovieDetails is a trimmed subset of TMDB's movie details, just enough for
// the Request modal (title, overview, poster) and detail pages.
type MovieDetails struct {
	ID                  int                 `json:"id"`
	Title               string              `json:"title"`
	Overview            string              `json:"overview"`
	Tagline             string              `json:"tagline,omitempty"`
	Status              string              `json:"status"`
	PosterPath          string              `json:"posterPath,omitempty"`
	BackdropPath        string              `json:"backdropPath,omitempty"`
	ReleaseDate         string              `json:"releaseDate,omitempty"`
	OriginalTitle       string              `json:"originalTitle,omitempty"`
	Popularity          float64             `json:"popularity"`
	VoteCount           int                 `json:"voteCount"`
	Runtime             int                 `json:"runtime,omitempty"`
	Budget              int64               `json:"budget"`
	Revenue             int64               `json:"revenue"`
	OriginalLanguage    string              `json:"originalLanguage"`
	ProductionCountries []ProductionCountry `json:"productionCountries"`
	VoteAverage         float64             `json:"voteAverage"`
	Genres              []Genre             `json:"genres"`
	ProductionCompanies []CompanyDetails    `json:"productionCompanies"`
	Cast                []Cast              `json:"cast"`
	Crew                []Crew              `json:"crew"`
	Keywords            []Keyword           `json:"keywords"`
	Collection          *Collection         `json:"collection,omitempty"`
	Certification       string              `json:"certification,omitempty"`
	TrailerKey          string              `json:"trailerKey,omitempty"`
	WatchProviders      []WatchProvider     `json:"watchProviders"`
	ImdbID              string              `json:"imdbId,omitempty"`
	TheatricalDate      string              `json:"theatricalDate,omitempty"`
	DigitalDate         string              `json:"digitalDate,omitempty"`
	PhysicalDate        string              `json:"physicalDate,omitempty"`
	AlternativeTitles   []AlternativeTitle  `json:"alternativeTitles,omitempty"`
}

type TvDetails struct {
	ID                  int                 `json:"id"`
	Name                string              `json:"name"`
	Overview            string              `json:"overview"`
	Tagline             string              `json:"tagline,omitempty"`
	Status              string              `json:"status"`
	PosterPath          string              `json:"posterPath,omitempty"`
	BackdropPath        string              `json:"backdropPath,omitempty"`
	FirstAirDate        string              `json:"firstAirDate,omitempty"`
	OriginalLanguage    string              `json:"originalLanguage"`
	ProductionCountries []ProductionCountry `json:"productionCountries"`
	VoteAverage         float64             `json:"voteAverage"`
	Seasons             []Season            `json:"seasons"`
	Genres              []Genre             `json:"genres"`
	ProductionCompanies []CompanyDetails    `json:"productionCompanies"`
	Networks            []CompanyDetails    `json:"networks"`
	Cast                []Cast              `json:"cast"`
	Crew                []Crew              `json:"crew"`
	Keywords            []Keyword           `json:"keywords"`
	Certification       string              `json:"certification,omitempty"`
	TrailerKey          string              `json:"trailerKey,omitempty"`
	WatchProviders      []WatchProvider     `json:"watchProviders"`
	ImdbID              string              `json:"imdbId,omitempty"`
	TvdbID              int                 `json:"tvdbId,omitempty"`
	NextAirDate         string              `json:"nextAirDate,omitempty"`
	EpisodeRunTime      int                 `json:"episodeRunTime,omitempty"`
}

// AlternativeTitle is a title a movie is known by in one country.
type AlternativeTitle struct {
	Country string `json:"iso_3166_1"`
	Title   string `json:"title"`
	Type    string `json:"type"`
}

type rawMovieDetails struct {
	AlternativeTitles   struct {
		Titles []AlternativeTitle `json:"titles"`
	} `json:"alternative_titles"`
	ID                  int                 `json:"id"`
	Title               string              `json:"title"`
	Overview            string              `json:"overview"`
	Tagline             string              `json:"tagline"`
	Status              string              `json:"status"`
	PosterPath          string              `json:"poster_path"`
	BackdropPath        string              `json:"backdrop_path"`
	ReleaseDate         string              `json:"release_date"`
	Runtime             int                 `json:"runtime"`
	Budget              int64               `json:"budget"`
	Revenue             int64               `json:"revenue"`
	OriginalLanguage    string              `json:"original_language"`
	ProductionCountries []ProductionCountry `json:"production_countries"`
	VoteAverage         float64             `json:"vote_average"`
	Genres              []Genre             `json:"genres"`
	ProductionCompanies []rawCompanyDetails `json:"production_companies"`
	ImdbID              string              `json:"imdb_id"`
	OriginalTitle       string              `json:"original_title"`
	Popularity          float64             `json:"popularity"`
	VoteCount           int                 `json:"vote_count"`
	Credits             struct {
		Cast []rawCast `json:"cast"`
		Crew []rawCrew `json:"crew"`
	} `json:"credits"`
	Keywords struct {
		Keywords []Keyword `json:"keywords"`
	} `json:"keywords"`
	BelongsToCollection *rawCollection `json:"belongs_to_collection"`
	ReleaseDates        struct {
		Results []struct {
			Iso31661     string `json:"iso_3166_1"`
			ReleaseDates []struct {
				Certification string `json:"certification"`
				// Type: TMDB's own release_dates.type code —
				// 1=Premiere, 2=Theatrical (limited), 3=Theatrical,
				// 4=Digital, 5=Physical, 6=TV.
				Type        int    `json:"type"`
				ReleaseDate string `json:"release_date"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	Videos         rawVideos `json:"videos"`
	WatchProviders struct {
		Results map[string]struct {
			Flatrate []rawWatchProvider `json:"flatrate"`
		} `json:"results"`
	} `json:"watch/providers"`
}

func toCast(raw []rawCast) []Cast {
	out := make([]Cast, 0, len(raw))
	for _, c := range raw {
		out = append(out, Cast{ID: c.ID, Name: c.Name, Character: c.Character, Order: c.Order, ProfilePath: c.ProfilePath})
	}
	return out
}

func toCompanies(raw []rawCompanyDetails) []CompanyDetails {
	out := make([]CompanyDetails, 0, len(raw))
	for _, c := range raw {
		out = append(out, CompanyDetails{ID: c.ID, Name: c.Name, LogoPath: c.LogoPath})
	}
	return out
}

func GetMovieDetails(id int) (MovieDetails, error) {
	raw, err := cache.Fetch(movieCache, fmt.Sprintf("%d", id), func() (rawMovieDetails, error) {
		params := url.Values{
			"api_key":            {apiKey},
			"append_to_response": {"credits,keywords,release_dates,videos,watch/providers,alternative_titles"},
		}
		resp, err := httpClient.Get(fmt.Sprintf("%s/movie/%d?%s", baseURL, id, params.Encode()))
		if err != nil {
			return rawMovieDetails{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return rawMovieDetails{}, fmt.Errorf("tmdb movie %d: status %d", id, resp.StatusCode)
		}
		var out rawMovieDetails
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return rawMovieDetails{}, err
		}
		return out, nil
	})
	if err != nil {
		return MovieDetails{}, err
	}

	out := MovieDetails{
		ID: raw.ID, Title: raw.Title, Overview: raw.Overview, Tagline: raw.Tagline, Status: raw.Status,
		PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath, ReleaseDate: raw.ReleaseDate, Runtime: raw.Runtime,
		Budget: raw.Budget, Revenue: raw.Revenue, OriginalLanguage: raw.OriginalLanguage,
		ProductionCountries: raw.ProductionCountries, VoteAverage: raw.VoteAverage,
		Genres: raw.Genres, ProductionCompanies: toCompanies(raw.ProductionCompanies),
		Cast: toCast(raw.Credits.Cast), Crew: toCrew(raw.Credits.Crew), Keywords: raw.Keywords.Keywords,
		TrailerKey: trailerKey(raw.Videos), ImdbID: raw.ImdbID,
		OriginalTitle: raw.OriginalTitle, Popularity: raw.Popularity, VoteCount: raw.VoteCount,
		AlternativeTitles: raw.AlternativeTitles.Titles,
	}
	if raw.BelongsToCollection != nil {
		out.Collection = &Collection{
			ID: raw.BelongsToCollection.ID, Name: raw.BelongsToCollection.Name,
			PosterPath: raw.BelongsToCollection.PosterPath, BackdropPath: raw.BelongsToCollection.BackdropPath,
		}
	}
	for _, r := range raw.ReleaseDates.Results {
		if r.Iso31661 != discoverRegion {
			continue
		}
		for _, rd := range r.ReleaseDates {
			if rd.Certification != "" && out.Certification == "" {
				out.Certification = rd.Certification
			}
			switch rd.Type {
			case 3:
				if out.TheatricalDate == "" {
					out.TheatricalDate = rd.ReleaseDate
				}
			case 4:
				if out.DigitalDate == "" {
					out.DigitalDate = rd.ReleaseDate
				}
			case 5:
				if out.PhysicalDate == "" {
					out.PhysicalDate = rd.ReleaseDate
				}
			}
		}
	}
	out.WatchProviders = toWatchProviders(raw.WatchProviders.Results[discoverRegion].Flatrate)
	return out, nil
}

type rawTvDetails struct {
	EpisodeRunTime      []int               `json:"episode_run_time"`
	ID                  int                 `json:"id"`
	Name                string              `json:"name"`
	Overview            string              `json:"overview"`
	Tagline             string              `json:"tagline"`
	Status              string              `json:"status"`
	PosterPath          string              `json:"poster_path"`
	BackdropPath        string              `json:"backdrop_path"`
	FirstAirDate        string              `json:"first_air_date"`
	OriginalLanguage    string              `json:"original_language"`
	ProductionCountries []ProductionCountry `json:"production_countries"`
	VoteAverage         float64             `json:"vote_average"`
	Genres              []Genre             `json:"genres"`
	ProductionCompanies []rawCompanyDetails `json:"production_companies"`
	Networks            []rawCompanyDetails `json:"networks"`
	Credits             struct {
		Cast []rawCast `json:"cast"`
		Crew []rawCrew `json:"crew"`
	} `json:"credits"`
	Keywords struct {
		Results []Keyword `json:"results"`
	} `json:"keywords"`
	ContentRatings struct {
		Results []struct {
			Iso31661 string `json:"iso_3166_1"`
			Rating   string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
	Videos         rawVideos `json:"videos"`
	WatchProviders struct {
		Results map[string]struct {
			Flatrate []rawWatchProvider `json:"flatrate"`
		} `json:"results"`
	} `json:"watch/providers"`
	Seasons []struct {
		ID           int    `json:"id"`
		SeasonNumber int    `json:"season_number"`
		Name         string `json:"name"`
		EpisodeCount int    `json:"episode_count"`
		PosterPath   string `json:"poster_path"`
	} `json:"seasons"`
	ExternalIDs struct {
		ImdbID string `json:"imdb_id"`
		TvdbID int    `json:"tvdb_id"`
	} `json:"external_ids"`
	NextEpisodeToAir struct {
		AirDate string `json:"air_date"`
	} `json:"next_episode_to_air"`
}

func GetTvDetails(id int) (TvDetails, error) {
	raw, err := cache.Fetch(tvCache, fmt.Sprintf("%d", id), func() (rawTvDetails, error) {
		params := url.Values{
			"api_key":            {apiKey},
			"append_to_response": {"credits,keywords,content_ratings,videos,watch/providers,external_ids"},
		}
		resp, err := httpClient.Get(fmt.Sprintf("%s/tv/%d?%s", baseURL, id, params.Encode()))
		if err != nil {
			return rawTvDetails{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return rawTvDetails{}, fmt.Errorf("tmdb tv %d: status %d", id, resp.StatusCode)
		}
		var out rawTvDetails
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return rawTvDetails{}, err
		}
		return out, nil
	})
	if err != nil {
		return TvDetails{}, err
	}
	out := TvDetails{
		ID: raw.ID, Name: raw.Name, Overview: raw.Overview, Tagline: raw.Tagline, Status: raw.Status,
		PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath, FirstAirDate: raw.FirstAirDate,
		OriginalLanguage: raw.OriginalLanguage, ProductionCountries: raw.ProductionCountries, VoteAverage: raw.VoteAverage,
		Genres: raw.Genres, ProductionCompanies: toCompanies(raw.ProductionCompanies), Networks: toCompanies(raw.Networks),
		Cast: toCast(raw.Credits.Cast), Crew: toCrew(raw.Credits.Crew), Keywords: raw.Keywords.Results,
		TrailerKey: trailerKey(raw.Videos), ImdbID: raw.ExternalIDs.ImdbID, TvdbID: raw.ExternalIDs.TvdbID,
		NextAirDate: raw.NextEpisodeToAir.AirDate,
	}
	if len(raw.EpisodeRunTime) > 0 {
		out.EpisodeRunTime = raw.EpisodeRunTime[0]
	}
	for _, r := range raw.ContentRatings.Results {
		if r.Iso31661 == discoverRegion {
			out.Certification = r.Rating
			break
		}
	}
	out.WatchProviders = toWatchProviders(raw.WatchProviders.Results[discoverRegion].Flatrate)
	for _, s := range raw.Seasons {
		// TMDB includes "season 0" for specials; keep it, matching upstream.
		out.Seasons = append(out.Seasons, Season{
			ID: s.ID, SeasonNumber: s.SeasonNumber, Name: s.Name, EpisodeCount: s.EpisodeCount, PosterPath: s.PosterPath,
		})
	}
	return out, nil
}

// Episode is a trimmed subset of TMDB's season-details episode entries, just
// enough for the season episode list on the TV detail page.
type Episode struct {
	ID            int    `json:"id"`
	EpisodeNumber int    `json:"episodeNumber"`
	Name          string `json:"name"`
	Overview      string `json:"overview"`
	AirDate       string `json:"airDate,omitempty"`
	StillPath     string `json:"stillPath,omitempty"`
	Runtime       int    `json:"runtime,omitempty"`
}

type SeasonWithEpisodes struct {
	ID       int       `json:"id"`
	Episodes []Episode `json:"episodes"`
	// MetadataSource is "tvdb" when the episodes are TheTVDB's.
	MetadataSource string `json:"metadataSource,omitempty"`
}

type rawSeasonDetails struct {
	ID       int `json:"id"`
	Episodes []struct {
		ID            int    `json:"id"`
		EpisodeNumber int    `json:"episode_number"`
		Name          string `json:"name"`
		Overview      string `json:"overview"`
		AirDate       string `json:"air_date"`
		StillPath     string `json:"still_path"`
		Runtime       int    `json:"runtime"`
	} `json:"episodes"`
}

// GetTvSeasonDetails returns a single season's episode list via TMDB's
// /tv/{id}/season/{season_number} endpoint.
func GetTvSeasonDetails(id, seasonNumber int) (SeasonWithEpisodes, error) {
	params := url.Values{"api_key": {apiKey}}
	resp, err := httpClient.Get(fmt.Sprintf("%s/tv/%d/season/%d?%s", baseURL, id, seasonNumber, params.Encode()))
	if err != nil {
		return SeasonWithEpisodes{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return SeasonWithEpisodes{}, fmt.Errorf("tmdb tv %d season %d: status %d", id, seasonNumber, resp.StatusCode)
	}
	var raw rawSeasonDetails
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return SeasonWithEpisodes{}, err
	}
	out := SeasonWithEpisodes{ID: raw.ID}
	for _, e := range raw.Episodes {
		out.Episodes = append(out.Episodes, Episode{
			ID: e.ID, EpisodeNumber: e.EpisodeNumber, Name: e.Name,
			Overview: e.Overview, AirDate: e.AirDate, StillPath: e.StillPath, Runtime: e.Runtime,
		})
	}
	return out, nil
}

// CompanyDetails and NetworkDetails are the trimmed shapes of TMDB's
// /company/{id} and /network/{id} endpoints — just enough for the Studio
// and Network discover pages' headers.
type CompanyDetails struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logoPath"`
}

type rawCompanyDetails struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	LogoPath string `json:"logo_path"`
}

// GetCompanyDetails fetches a production company's name/logo.
func GetCompanyDetails(id int) (CompanyDetails, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/company/%d?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return CompanyDetails{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return CompanyDetails{}, fmt.Errorf("tmdb company %d: status %d", id, resp.StatusCode)
	}
	var raw rawCompanyDetails
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return CompanyDetails{}, err
	}
	return CompanyDetails{ID: raw.ID, Name: raw.Name, LogoPath: raw.LogoPath}, nil
}

// GetNetworkDetails fetches a TV network's name/logo.
func GetNetworkDetails(id int) (CompanyDetails, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/network/%d?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return CompanyDetails{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return CompanyDetails{}, fmt.Errorf("tmdb network %d: status %d", id, resp.StatusCode)
	}
	var raw rawCompanyDetails
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return CompanyDetails{}, err
	}
	return CompanyDetails{ID: raw.ID, Name: raw.Name, LogoPath: raw.LogoPath}, nil
}

// GetMovieRecommendations/GetMovieSimilar/GetTvRecommendations/GetTvSimilar
// back the detail pages' Recommendations/Similar sliders.
func GetMovieRecommendations(id, page int) (PageResult, error) {
	sr, err := get(fmt.Sprintf("/movie/%d/recommendations", id), url.Values{"page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "movie"), nil
}

func GetMovieSimilar(id, page int) (PageResult, error) {
	sr, err := get(fmt.Sprintf("/movie/%d/similar", id), url.Values{"page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "movie"), nil
}

func GetTvRecommendations(id, page int) (PageResult, error) {
	sr, err := get(fmt.Sprintf("/tv/%d/recommendations", id), url.Values{"page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "tv"), nil
}

func GetTvSimilar(id, page int) (PageResult, error) {
	sr, err := get(fmt.Sprintf("/tv/%d/similar", id), url.Values{"page": {itoa(page)}})
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "tv"), nil
}

type findResponse struct {
	MovieResults []rawResult `json:"movie_results"`
	TvResults    []rawResult `json:"tv_results"`
}

// FindByExternalID resolves an imdb_id or tvdb_id to a TMDB movie/tv ID, the
// Go equivalent of TheMovieDb.getByExternalId(), used by the Plex library
// scanner when an item's GUID carries an IMDb or TVDB ID instead of a TMDB
// one directly. source is "imdb_id" or "tvdb_id". Returns (0, 0) with no
// error if TMDB has no match.
func FindByExternalID(externalID, source string) (movieID, tvID int, err error) {
	params := url.Values{"api_key": {apiKey}, "external_source": {source}}
	resp, err := httpClient.Get(fmt.Sprintf("%s/find/%s?%s", baseURL, externalID, params.Encode()))
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, 0, fmt.Errorf("tmdb find %s: status %d", externalID, resp.StatusCode)
	}
	var fr findResponse
	if err := json.NewDecoder(resp.Body).Decode(&fr); err != nil {
		return 0, 0, err
	}
	if len(fr.MovieResults) > 0 {
		movieID = fr.MovieResults[0].ID
	}
	if len(fr.TvResults) > 0 {
		tvID = fr.TvResults[0].ID
	}
	return movieID, tvID, nil
}

func itoa(i int) string {
	if i <= 0 {
		i = 1
	}
	return fmt.Sprintf("%d", i)
}

// PersonDetails is a trimmed shape of TMDB's /person/{id}, enough for the
// Person detail page (mirrors server/models/Person.ts's PersonDetails).
type PersonDetails struct {
	ID                 int      `json:"id"`
	Name               string   `json:"name"`
	Biography          string   `json:"biography"`
	Birthday           string   `json:"birthday,omitempty"`
	Deathday           string   `json:"deathday,omitempty"`
	PlaceOfBirth       string   `json:"placeOfBirth,omitempty"`
	ProfilePath        string   `json:"profilePath,omitempty"`
	AlsoKnownAs        []string `json:"alsoKnownAs,omitempty"`
	ImdbID             string   `json:"imdbId,omitempty"`
	KnownForDepartment string   `json:"knownForDepartment,omitempty"`
}

type rawPersonDetails struct {
	ID                 int      `json:"id"`
	Name               string   `json:"name"`
	Biography          string   `json:"biography"`
	Birthday           string   `json:"birthday"`
	Deathday           string   `json:"deathday"`
	PlaceOfBirth       string   `json:"place_of_birth"`
	ProfilePath        string   `json:"profile_path"`
	AlsoKnownAs        []string `json:"also_known_as"`
	ImdbID             string   `json:"imdb_id"`
	KnownForDepartment string   `json:"known_for_department"`
}

// GetPersonDetails fetches a person's biography/birth details.
func GetPersonDetails(id int) (PersonDetails, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/person/%d?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return PersonDetails{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return PersonDetails{}, fmt.Errorf("tmdb person %d: status %d", id, resp.StatusCode)
	}
	var raw rawPersonDetails
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return PersonDetails{}, err
	}
	return PersonDetails{
		ID: raw.ID, Name: raw.Name, Biography: raw.Biography, Birthday: raw.Birthday,
		Deathday: raw.Deathday, PlaceOfBirth: raw.PlaceOfBirth, ProfilePath: raw.ProfilePath,
		AlsoKnownAs: raw.AlsoKnownAs, ImdbID: raw.ImdbID, KnownForDepartment: raw.KnownForDepartment,
	}, nil
}

// CreditItem is one entry of a person's combined movie+TV credits: a Result
// plus the character played (cast) or job held (crew) on that title.
type CreditItem struct {
	Result
	Character string `json:"character,omitempty"`
	Job       string `json:"job,omitempty"`
}

type rawCreditItem struct {
	rawResult
	Character string `json:"character"`
	Job       string `json:"job"`
}

// PersonCombinedCredits mirrors TMDB's /person/{id}/combined_credits.
type PersonCombinedCredits struct {
	Cast []CreditItem `json:"cast"`
	Crew []CreditItem `json:"crew"`
}

// GetPersonCombinedCredits fetches a person's movie+TV cast and crew credits.
func GetPersonCombinedCredits(id int) (PersonCombinedCredits, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/person/%d/combined_credits?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return PersonCombinedCredits{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return PersonCombinedCredits{}, fmt.Errorf("tmdb person %d combined_credits: status %d", id, resp.StatusCode)
	}
	var raw struct {
		Cast []rawCreditItem `json:"cast"`
		Crew []rawCreditItem `json:"crew"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return PersonCombinedCredits{}, err
	}
	toCredits := func(items []rawCreditItem) []CreditItem {
		out := make([]CreditItem, 0, len(items))
		for _, it := range items {
			if it.MediaType == "person" || it.MediaType == "" {
				continue
			}
			out = append(out, CreditItem{Result: it.rawResult.toResult(""), Character: it.Character, Job: it.Job})
		}
		return out
	}
	return PersonCombinedCredits{Cast: toCredits(raw.Cast), Crew: toCredits(raw.Crew)}, nil
}

// CollectionDetails mirrors TMDB's /collection/{id}, with its member movies
// as Parts (mediaType forced to "movie").
type CollectionDetails struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Overview     string   `json:"overview"`
	PosterPath   string   `json:"posterPath,omitempty"`
	BackdropPath string   `json:"backdropPath,omitempty"`
	Parts        []Result `json:"parts"`
}

type rawCollectionDetails struct {
	ID           int         `json:"id"`
	Name         string      `json:"name"`
	Overview     string      `json:"overview"`
	PosterPath   string      `json:"poster_path"`
	BackdropPath string      `json:"backdrop_path"`
	Parts        []rawResult `json:"parts"`
}

// GetCollectionDetails fetches a movie collection (e.g. "The Avengers
// Collection") and its member movies.
func GetCollectionDetails(id int) (CollectionDetails, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/collection/%d?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return CollectionDetails{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return CollectionDetails{}, fmt.Errorf("tmdb collection %d: status %d", id, resp.StatusCode)
	}
	var raw rawCollectionDetails
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return CollectionDetails{}, err
	}
	parts := make([]Result, 0, len(raw.Parts))
	for _, p := range raw.Parts {
		parts = append(parts, p.toResult("movie"))
	}
	return CollectionDetails{
		ID: raw.ID, Name: raw.Name, Overview: raw.Overview,
		PosterPath: raw.PosterPath, BackdropPath: raw.BackdropPath, Parts: parts,
	}, nil
}

// Region mirrors TMDB's /configuration/countries entries (also reused for
// /watch/providers/regions, which has the same shape).
type Region struct {
	ISO31661    string `json:"iso_3166_1"`
	EnglishName string `json:"english_name"`
}

// Language mirrors TMDB's /configuration/languages entries.
type Language struct {
	ISO6391     string `json:"iso_639_1"`
	EnglishName string `json:"english_name"`
}

// GetRegions mirrors GET /api/v1/regions.
func GetRegions() ([]Region, error) {
	resp, err := httpClient.Get(baseURL + "/configuration/countries?" + url.Values{"api_key": {apiKey}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tmdb countries: status %d", resp.StatusCode)
	}
	var regions []Region
	if err := json.NewDecoder(resp.Body).Decode(&regions); err != nil {
		return nil, err
	}
	sort.Slice(regions, func(i, j int) bool { return regions[i].EnglishName < regions[j].EnglishName })
	return regions, nil
}

// GetLanguages mirrors GET /api/v1/languages.
func GetLanguages() ([]Language, error) {
	resp, err := httpClient.Get(baseURL + "/configuration/languages?" + url.Values{"api_key": {apiKey}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tmdb languages: status %d", resp.StatusCode)
	}
	var languages []Language
	if err := json.NewDecoder(resp.Body).Decode(&languages); err != nil {
		return nil, err
	}
	sort.Slice(languages, func(i, j int) bool { return languages[i].EnglishName < languages[j].EnglishName })
	return languages, nil
}

// GetWatchProviderRegions mirrors GET /api/v1/watchproviders/regions.
func GetWatchProviderRegions() ([]Region, error) {
	resp, err := httpClient.Get(baseURL + "/watch/providers/regions?" + url.Values{"api_key": {apiKey}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tmdb watch provider regions: status %d", resp.StatusCode)
	}
	var wrapped struct {
		Results []Region `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrapped); err != nil {
		return nil, err
	}
	return wrapped.Results, nil
}

// WatchProviderDetails mirrors upstream's mapWatchProviderDetails (server/models/common.ts).
type WatchProviderDetails struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	LogoPath        string `json:"logoPath,omitempty"`
	DisplayPriority int    `json:"displayPriority"`
}

type rawWatchProviderDetails struct {
	ProviderID      int    `json:"provider_id"`
	ProviderName    string `json:"provider_name"`
	LogoPath        string `json:"logo_path"`
	DisplayPriority int    `json:"display_priority"`
}

func getWatchProviders(path, watchRegion string) ([]WatchProviderDetails, error) {
	resp, err := httpClient.Get(baseURL + path + "?" + url.Values{"api_key": {apiKey}, "watch_region": {watchRegion}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("tmdb %s: status %d", path, resp.StatusCode)
	}
	var wrapped struct {
		Results []rawWatchProviderDetails `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrapped); err != nil {
		return nil, err
	}
	out := make([]WatchProviderDetails, 0, len(wrapped.Results))
	for _, p := range wrapped.Results {
		out = append(out, WatchProviderDetails{ID: p.ProviderID, Name: p.ProviderName, LogoPath: p.LogoPath, DisplayPriority: p.DisplayPriority})
	}
	return out, nil
}

// GetMovieWatchProviders mirrors GET /api/v1/watchproviders/movies.
func GetMovieWatchProviders(watchRegion string) ([]WatchProviderDetails, error) {
	return getWatchProviders("/watch/providers/movie", watchRegion)
}

// GetTvWatchProviders mirrors GET /api/v1/watchproviders/tv.
func GetTvWatchProviders(watchRegion string) ([]WatchProviderDetails, error) {
	return getWatchProviders("/watch/providers/tv", watchRegion)
}

// ErrKeywordNotFound means TMDB has no keyword with that id.
var ErrKeywordNotFound = errors.New("tmdb keyword not found")

// GetKeywordDetails mirrors GET /api/v1/keyword/{keywordId}.
func GetKeywordDetails(id int) (Keyword, error) {
	resp, err := httpClient.Get(fmt.Sprintf("%s/keyword/%d?%s", baseURL, id, url.Values{"api_key": {apiKey}}.Encode()))
	if err != nil {
		return Keyword{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Keyword{}, ErrKeywordNotFound
	}
	if resp.StatusCode >= 400 {
		return Keyword{}, fmt.Errorf("tmdb keyword %d: status %d", id, resp.StatusCode)
	}
	var kw Keyword
	if err := json.NewDecoder(resp.Body).Decode(&kw); err != nil {
		return Keyword{}, err
	}
	return kw, nil
}

// KeywordSearchResponse mirrors TMDB's /search/keyword response.
type KeywordSearchResponse struct {
	Page         int       `json:"page"`
	Results      []Keyword `json:"results"`
	TotalPages   int       `json:"total_pages"`
	TotalResults int       `json:"total_results"`
}

// SearchKeyword mirrors GET /api/v1/search/keyword.
func SearchKeyword(query string, page int) (KeywordSearchResponse, error) {
	if page < 1 {
		page = 1
	}
	resp, err := httpClient.Get(baseURL + "/search/keyword?" + url.Values{"api_key": {apiKey}, "query": {query}, "page": {itoa(page)}}.Encode())
	if err != nil {
		return KeywordSearchResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return KeywordSearchResponse{}, fmt.Errorf("tmdb search keyword: status %d", resp.StatusCode)
	}
	var out KeywordSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return KeywordSearchResponse{}, err
	}
	return out, nil
}

// CompanySearchResult mirrors a single entry of TMDB's /search/company response.
type CompanySearchResult struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logo_path"`
	OriginCountry string `json:"origin_country"`
}

// CompanySearchResponse mirrors TMDB's /search/company response.
type CompanySearchResponse struct {
	Page         int                   `json:"page"`
	Results      []CompanySearchResult `json:"results"`
	TotalPages   int                   `json:"total_pages"`
	TotalResults int                   `json:"total_results"`
}

// SearchCompany mirrors GET /api/v1/search/company.
func SearchCompany(query string, page int) (CompanySearchResponse, error) {
	if page < 1 {
		page = 1
	}
	resp, err := httpClient.Get(baseURL + "/search/company?" + url.Values{"api_key": {apiKey}, "query": {query}, "page": {itoa(page)}}.Encode())
	if err != nil {
		return CompanySearchResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return CompanySearchResponse{}, fmt.Errorf("tmdb search company: status %d", resp.StatusCode)
	}
	var out CompanySearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return CompanySearchResponse{}, err
	}
	return out, nil
}

// SearchMovies searches movies only, optionally narrowed to a release year
// (pass 0 for any year).
func SearchMovies(query string, year int) (PageResult, error) {
	params := url.Values{"query": {query}}
	if year > 0 {
		params.Set("year", itoa(year))
	}
	sr, err := get("/search/movie", params)
	if err != nil {
		return PageResult{}, err
	}
	return toPageResult(sr, "movie"), nil
}
