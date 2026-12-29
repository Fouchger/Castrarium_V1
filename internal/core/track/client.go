// Package track is the download state machine and its reconciliation with the
// download client (docs/design/download-pipeline.md section 5.2).
package track

import (
	"context"
	"errors"
	"time"
)

// ErrAlreadyAdded is returned by Add when the client already has the torrent.
var ErrAlreadyAdded = errors.New("the download client already has this torrent")

// AddRequest is one torrent to add. The hash is known before the torrent is
// added, and exactly one of File and Magnet is set.
type AddRequest struct {
	InfoHash     string
	File         []byte
	Magnet       string
	Category     string
	SavePath     string // empty: the category's folder
	SkipChecking bool
}

// Torrent is what the client reports about one torrent.
type Torrent struct {
	Hash        string
	Name        string
	Category    string
	State       string // qBittorrent's state name
	Progress    float64
	Size        int64
	SavePath    string
	ContentPath string
	Ratio       float64
	SeedingTime time.Duration
}

// File is one file of a torrent, relative to its save path.
type File struct {
	Name     string
	Size     int64
	Progress float64
}

// Filter narrows a listing; the zero value lists every torrent in every
// category.
type Filter struct {
	Hashes   []string
	Category string
}

// DownloadClient is the torrent client, qBittorrent today. A nil error from
// Add is not proof the torrent was added: ask for its hash (section 5.1).
type DownloadClient interface {
	Add(ctx context.Context, req AddRequest) error
	List(ctx context.Context, filter Filter) ([]Torrent, error)
	Files(ctx context.Context, hash string) ([]File, error)
	Remove(ctx context.Context, hash string, deleteData bool) error
}
