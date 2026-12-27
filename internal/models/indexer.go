package models

// Indexer protocol values, mirroring Prowlarr's Torrent/Usenet distinction.
const (
	IndexerProtocolTorrent = "torrent"
	IndexerProtocolUsenet  = "usenet"
)

// IndexerImplementation values. Torznab is a generic Torznab/Newznab-
// protocol client, for any indexer (private tracker, Usenet indexer, or an
// upstream Prowlarr/Jackett instance) that speaks that standard API.
// Cardigann drives internal/cardigann's HTML-scraping engine against one
// of its bundled per-site definitions instead, for trackers with no native
// API — see issue #245.
const (
	IndexerImplementationTorznab   = "torznab"
	IndexerImplementationCardigann = "cardigann"
)

// IndexerHistoryEvent values, the two of Prowlarr's History event types this
// module records.
const (
	IndexerHistoryEventQuery = "indexerQuery"
	IndexerHistoryEventGrab  = "releaseGrabbed"
)

// Where an indexer query or grab came from, shown in History's Source column.
const (
	IndexerSourceSearch = "Search"
	IndexerSourceTest   = "Test"
	IndexerSourceFeed   = "Feed"
)
