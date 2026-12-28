package models

import "time"

// Where a grabbed release came from, Radarr's ReleaseSourceType.
const (
	ReleaseSourceSearch            = "Search"
	ReleaseSourceUserInvokedSearch = "UserInvokedSearch"
	ReleaseSourceInteractiveSearch = "InteractiveSearch"
)

// HistoryData is what a history event knows beyond its columns, Radarr's
// History.Data. Which fields are set depends on the event.
type HistoryData struct {
	// Grabbed (and carried over to the import and failure of it).
	GUID           string     `json:"guid,omitempty"`
	InfoURL        string     `json:"infoUrl,omitempty"`
	Size           int64      `json:"size,omitempty"`
	PublishDate    *time.Time `json:"publishedDate,omitempty"`
	ReleaseSource  string     `json:"releaseSource,omitempty"`
	ReleaseGroup   string     `json:"releaseGroup,omitempty"`
	DownloadClient string     `json:"downloadClient,omitempty"`
	IndexerFlags   int        `json:"indexerFlags,omitempty"`
	LanguageIDs    []int      `json:"languageIds,omitempty"`
	Proper         bool       `json:"proper,omitempty"`
	Real           bool       `json:"real,omitempty"`
	// Imported.
	DroppedPath  string `json:"droppedPath,omitempty"`
	ImportedPath string `json:"importedPath,omitempty"`
	// Deleted.
	Reason string `json:"reason,omitempty"`
	// Failed.
	Message string `json:"message,omitempty"`
	// Renamed.
	SourcePath         string `json:"sourcePath,omitempty"`
	SourceRelativePath string `json:"sourceRelativePath,omitempty"`
	Path               string `json:"path,omitempty"`
	RelativePath       string `json:"relativePath,omitempty"`
}

// ReleaseGrab is a release to send to the download client.
type ReleaseGrab struct {
	DownloadURL string
	Title       string
	IndexerName string
	// Quality overrides the one the title names.
	Quality string
	// InfoHash is the torrent's, when the indexer gives it.
	InfoHash string
	Data     HistoryData
}

// BlocklistedRelease is one entry of Radarr's Blocklist.
type BlocklistedRelease struct {
	ID          int
	MovieID     int
	SourceTitle string
	TorrentHash string
	IndexerName string
	Message     string
}
