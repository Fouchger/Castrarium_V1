package connect

import "github.com/Fouchger/Castrarium/internal/tmdb"

// PosterURL is TMDB's own address of an image, which a service can fetch.
func PosterURL(path string) string {
	if path == "" {
		return ""
	}
	return "https://image.tmdb.org/t/p/original" + path
}

// enrich reads what messages show which the library does not keep.
func enrich(e *Event) {
	m := e.Media
	if m == nil || m.TmdbID == 0 || m.Overview != "" {
		return
	}
	var overview, poster, backdrop, imdb string
	var genres []tmdb.Genre
	if e.Kind == Movie {
		d, err := tmdb.GetMovieDetails(m.TmdbID)
		if err != nil {
			return
		}
		overview, poster, backdrop, imdb, genres = d.Overview, d.PosterPath, d.BackdropPath, d.ImdbID, d.Genres
	} else {
		d, err := tmdb.GetTvDetails(m.TmdbID)
		if err != nil {
			return
		}
		overview, poster, backdrop, imdb, genres = d.Overview, d.PosterPath, d.BackdropPath, d.ImdbID, d.Genres
	}
	full := *m
	full.Overview, full.ImdbID, full.FanartURL = overview, imdb, PosterURL(backdrop)
	if full.PosterURL == "" {
		full.PosterURL = PosterURL(poster)
	}
	if len(full.Genres) == 0 {
		for _, g := range genres {
			full.Genres = append(full.Genres, g.Name)
		}
	}
	e.Media = &full
}
