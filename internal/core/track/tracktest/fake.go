// Package tracktest is a download client in memory, for tests.
package tracktest

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/Fouchger/Castrarium/internal/core/track"
)

// Client implements track.DownloadClient. Set the fields to make it fail the
// ways a real client does.
type Client struct {
	mu       sync.Mutex
	torrents []track.Torrent
	files    map[string][]track.File

	AddErr     error // Add fails
	DropAdds   bool  // Add answers success but adds nothing
	ListErr    error // List and Files fail
	RemoveErr  error // Remove fails
	Removed    []string
	DeletedAll []string // hashes removed together with their data
}

var _ track.DownloadClient = (*Client)(nil)

// Put adds or replaces a torrent, as if the client had moved it on.
func (c *Client) Put(t track.Torrent, files ...track.File) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t.Hash = strings.ToLower(t.Hash)
	if i := c.index(t.Hash); i >= 0 {
		c.torrents[i] = t
	} else {
		c.torrents = append(c.torrents, t)
	}
	if len(files) > 0 {
		if c.files == nil {
			c.files = map[string][]track.File{}
		}
		c.files[t.Hash] = files
	}
}

func (c *Client) index(hash string) int {
	return slices.IndexFunc(c.torrents, func(t track.Torrent) bool { return strings.EqualFold(t.Hash, hash) })
}

// Add implements track.DownloadClient.
func (c *Client) Add(_ context.Context, req track.AddRequest) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.AddErr != nil:
		return c.AddErr
	case c.index(req.InfoHash) >= 0:
		return track.ErrAlreadyAdded
	case c.DropAdds:
		return nil
	}
	c.torrents = append(c.torrents, track.Torrent{
		Hash: strings.ToLower(req.InfoHash), Category: req.Category, SavePath: req.SavePath, State: "downloading",
	})
	return nil
}

// List implements track.DownloadClient.
func (c *Client) List(_ context.Context, filter track.Filter) ([]track.Torrent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ListErr != nil {
		return nil, c.ListErr
	}
	var out []track.Torrent
	for _, t := range c.torrents {
		wanted := len(filter.Hashes) == 0 ||
			slices.ContainsFunc(filter.Hashes, func(h string) bool { return strings.EqualFold(h, t.Hash) })
		if wanted && (filter.Category == "" || t.Category == filter.Category) {
			out = append(out, t)
		}
	}
	return out, nil
}

// Files implements track.DownloadClient.
func (c *Client) Files(_ context.Context, hash string) ([]track.File, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ListErr != nil {
		return nil, c.ListErr
	}
	return slices.Clone(c.files[strings.ToLower(hash)]), nil
}

// Remove implements track.DownloadClient. Removing a torrent which is not
// there succeeds, as in qBittorrent.
func (c *Client) Remove(_ context.Context, hash string, deleteData bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.RemoveErr != nil {
		return c.RemoveErr
	}
	i := c.index(hash)
	if i < 0 {
		return nil
	}
	c.torrents = slices.Delete(c.torrents, i, i+1)
	c.Removed = append(c.Removed, strings.ToLower(hash))
	if deleteData {
		c.DeletedAll = append(c.DeletedAll, strings.ToLower(hash))
	}
	return nil
}
