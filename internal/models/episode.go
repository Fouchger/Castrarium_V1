package models

// Episode is one episode row (see 0020_series_episodes.sql), optionally
// carrying its parent series' own context (SeriesID/SeriesTitle,
// Profile) -- populated when a handler lists episodes across every
// series (Wanted, Calendar) rather than one series' own season list,
// where that context would be redundant.
type Episode struct {
	ID            int    `json:"id"`
	SeasonID      int    `json:"seasonId"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
	AirDate       string `json:"airDate,omitempty"`
	Monitored     bool   `json:"monitored"`
	HasFile       bool   `json:"hasFile"`
	FileQuality   string `json:"fileQuality,omitempty"`
	SeriesID      int    `json:"seriesId,omitempty"`
	SeriesTitle   string `json:"seriesTitle,omitempty"`
	Profile       QualityProfile `json:"-"`
	// Runtime is the minutes TMDB gives the episode, SeriesRuntime the
	// series' usual one; 0 when unknown.
	Runtime       int `json:"-"`
	SeriesRuntime int `json:"-"`
	CutoffUnmet   bool   `json:"cutoffUnmet"`
}
