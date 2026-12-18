package definition

import "time"

// Result is one parsed row from a search response, independent of any one site's HTML structure.
type Result struct {
	Title       string
	DownloadURL string
	InfoURL     string
	SizeBytes   int64
	Seeders     int
	Leechers    int
	PublishDate time.Time
	Categories  []int // standard Torznab category IDs, see internal/indexers/category
}
