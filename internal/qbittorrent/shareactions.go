// Castrarium never lets qBittorrent delete a torrent's files on its own:
// design/download-pipeline.md, section 7, invariant 2.

package qbittorrent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	shareActionStop              = "Stop"
	shareActionRemoveWithContent = "RemoveWithContent"

	// qBittorrent's max_ratio_act preference.
	maxRatioActStop              = 0
	maxRatioActRemoveWithContent = 3
)

// RemovesFiles reports whether any category deletes its torrents' files once a
// share limit is reached.
func RemovesFiles(categories map[string]Category) bool {
	for _, c := range categories {
		if c.ShareLimitAction == shareActionRemoveWithContent {
			return true
		}
	}
	return false
}

// keepingFiles returns categories with every action that deletes files turned
// into "stop".
func keepingFiles(categories map[string]Category) map[string]Category {
	out := make(map[string]Category, len(categories))
	for name, c := range categories {
		if c.ShareLimitAction == shareActionRemoveWithContent {
			c.ShareLimitAction = shareActionStop
		}
		out[name] = c
	}
	return out
}

// DisableFileRemoval turns qBittorrent's global share action into "stop" if it
// is set to delete files, and reports whether it was.
func (c *Client) DisableFileRemoval(ctx context.Context) (bool, error) {
	prefs, err := c.GetPreferences(ctx)
	if err != nil {
		return false, err
	}
	if act, ok := prefs["max_ratio_act"].(float64); !ok || int(act) != maxRatioActRemoveWithContent {
		return false, nil
	}
	return true, c.SetPreferences(ctx, map[string]interface{}{"max_ratio_act": maxRatioActStop})
}

// SavePaths is every folder qBittorrent is set to download into: its default
// and each category's own.
func (c *Client) SavePaths(ctx context.Context) ([]string, error) {
	prefs, err := c.GetPreferences(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v2/torrents/categories", nil)
	if err != nil {
		return nil, err
	}
	c.setAuth(req)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connecting to qbittorrent WebUI at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qbittorrent WebUI returned %s listing categories", resp.Status)
	}
	var categories map[string]struct {
		SavePath string `json:"savePath"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&categories); err != nil {
		return nil, fmt.Errorf("parsing qbittorrent categories: %w", err)
	}
	var paths []string
	if p, ok := prefs["save_path"].(string); ok && p != "" {
		paths = append(paths, p)
	}
	for _, category := range categories {
		if category.SavePath != "" {
			paths = append(paths, category.SavePath)
		}
	}
	return paths, nil
}
