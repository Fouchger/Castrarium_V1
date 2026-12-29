package models

import "time"

// SeriesLibraryEntry is one title in Castrarium's own Sonarr-equivalent
// library — a TV series the user has told Castrarium to manage,
// independent of Seerr-style request tracking (see Media/MediaRequest).
// No season/episode or file-state fields yet (see issue #251) -- this
// phase tracks a series as a single entry, the way MovieLibraryEntry
// looked before #200 added per-movie file state.
type SeriesLibraryEntry struct {
	ID               int       `json:"id"`
	TmdbID           int       `json:"tmdbId"`
	Title            string    `json:"title"`
	Year             int       `json:"year,omitempty"`
	PosterPath       string    `json:"posterPath,omitempty"`
	Monitored        bool      `json:"monitored"`
	QualityProfileID int       `json:"qualityProfileId"`
	QualityProfile   string    `json:"qualityProfile"`
	RootFolder       string    `json:"rootFolder"`
	AddedAt          time.Time `json:"addedAt"`
	// FolderPath is the folder Library Import found the series in, "" if
	// Castrarium's own naming decides it.
	FolderPath       string   `json:"folderPath,omitempty"`
	SeriesType       string   `json:"seriesType"`
	SeasonFolder     bool     `json:"seasonFolder"`
	Status           string   `json:"status"`
	Network          string   `json:"network,omitempty"`
	Genres           []string `json:"genres"`
	Certification    string   `json:"certification,omitempty"`
	OriginalLanguage string   `json:"originalLanguage,omitempty"`
	OriginalCountry  string   `json:"originalCountry,omitempty"`
	Rating           float64  `json:"rating"`
	MonitorNewItems  string   `json:"monitorNewItems"`
	Language         string   `json:"language"`
	// TvdbID and ImdbID are 0 and "" until the metadata has given them.
	TvdbID int    `json:"tvdbId,omitempty"`
	ImdbID string `json:"imdbId,omitempty"`
	// Numbering is the source of the episode numbers: "tmdb" or "tvdb".
	Numbering string `json:"numbering,omitempty"`
}
