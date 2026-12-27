package models

import "time"

// Download history event types, mirroring Radarr's own History event kinds
// (trimmed to the ones this app actually produces).
const (
	DownloadEventGrabbed  = "grabbed"
	DownloadEventImported = "imported"
	DownloadEventFailed   = "failed"
	// Movie files deleted or renamed; these say nothing about downloads.
	DownloadEventDeleted = "deleted"
	DownloadEventRenamed = "renamed"
)

// DownloadHistoryEntry is one row of Castrarium's own Radarr/Sonarr-
// equivalent History (see internal/db/download_history.go) -- either a
// movie or an episode event, never both (see 0021_episode_download_history.sql).
// SeriesTitle already carries its episode's "SxxEyy" code baked in (same
// formatting handleGetCalendar uses), so the frontend needs no separate
// season/episode fields to display it.
type DownloadHistoryEntry struct {
	ID            int         `json:"id"`
	MovieID       int         `json:"movieId,omitempty"`
	MovieTitle    string      `json:"movieTitle,omitempty"`
	EpisodeID     int         `json:"episodeId,omitempty"`
	SeriesTitle   string      `json:"seriesTitle,omitempty"`
	SeasonNumber  int         `json:"seasonNumber,omitempty"`
	EpisodeNumber int         `json:"episodeNumber,omitempty"`
	EventType     string      `json:"eventType"`
	SourceTitle   string      `json:"sourceTitle"`
	Quality       string      `json:"quality"`
	TorrentHash   string      `json:"torrentHash,omitempty"`
	IndexerName   string      `json:"indexerName,omitempty"`
	CreatedAt     time.Time   `json:"createdAt"`
	Data          HistoryData `json:"data"`
}
