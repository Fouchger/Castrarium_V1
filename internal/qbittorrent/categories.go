package qbittorrent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Category mirrors qBittorrent's own on-disk schema for a single category
// (see CategoriesPath) — not its WebUI API's category object, which only
// has a name and save path: the API has no way to set a category's share
// limits (ratio_limit, seeding_time_limit, inactive_seeding_time_limit,
// share_limit_action) at all, confirmed against both the 4.1 and 5.0 WebUI
// API docs, so this file is the only way to apply them.
type Category struct {
	DownloadPath             *string `json:"download_path"`
	InactiveSeedingTimeLimit int     `json:"inactive_seeding_time_limit"`
	RatioLimit               float64 `json:"ratio_limit"`
	SavePath                 string  `json:"save_path"`
	SeedingTimeLimit         int     `json:"seeding_time_limit"`
	ShareLimitAction         string  `json:"share_limit_action"`
}

// CategoriesPath is where qbittorrent stores categories.json, alongside
// qBittorrent.conf itself.
func CategoriesPath(appdataDir string) string {
	return filepath.Join(filepath.Dir(ConfigPath(appdataDir)), "categories.json")
}

// strPtr is a small helper so DefaultCategories can write "download_path":
// "" (as opposed to null) for the categories whose real config has it that
// way.
func strPtr(s string) *string { return &s }

// DefaultCategories mirrors a real, working categories.json — the *arr
// apps' own download/complete categories, plus Torrentleech — used as this
// app's shipped defaults and shown whenever categories.json doesn't exist
// yet. The real config's placeholder categories with no save path of their
// own (lidarr, prowlarr, radarr, sonarr, Torrentleech_qbittorent-download,
// torrentleech_qbittorrent-complete) are left out: they're not wired to
// anything on disk and just clutter the list.
func DefaultCategories() map[string]Category {
	return map[string]Category{
		"lidarr-complete":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/lidarr/complete", ShareLimitAction: "Default", DownloadPath: strPtr("")},
		"lidarr-download":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/lidarr/download", ShareLimitAction: "Default"},
		"radarr-complete":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/radarr/complete", ShareLimitAction: "Default"},
		"radarr-download":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/radarr/download", ShareLimitAction: "Default"},
		"sonarr-complete":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/sonarr/complete", ShareLimitAction: "Default"},
		"sonarr-download":                  {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/sonarr/download", ShareLimitAction: "Default"},
		"torrentleech_lidarr-complete":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/complete-music", ShareLimitAction: "Default"},
		"torrentleech_lidarr-download":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/download", ShareLimitAction: "Default"},
		"torrentleech_radarr-complete":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/complete-movie", ShareLimitAction: "Default"},
		"torrentleech_radarr-download":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/download", ShareLimitAction: "Default"},
		"torrentleech_sonarr-complete":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/complete-tv", ShareLimitAction: "Default"},
		"torrentleech_sonarr-download":     {RatioLimit: -2, InactiveSeedingTimeLimit: -2, SeedingTimeLimit: -2, SavePath: "/data/downloads/torrentleech/download", ShareLimitAction: "Default"},
	}
}

// GetCategories reads path (categories.json), or returns DefaultCategories
// if it doesn't exist yet.
func GetCategories(path string) (map[string]Category, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultCategories(), nil
		}
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}

	var categories map[string]Category
	if err := json.Unmarshal(data, &categories); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return categories, nil
}

// SetCategories writes categories to path (categories.json) as qbittorrent
// itself would, replacing the file in full — unlike qBittorrent.conf, which
// this package edits line-by-line, qbittorrent treats categories.json as
// one opaque blob it overwrites wholesale on every category change, so
// there's no "unrelated content to preserve" concern here.
//
// Only safe to call while qbittorrent is not running: see
// SetWebUICredentials's own doc comment for why.
func SetCategories(path string, categories map[string]Category) error {
	data, err := json.MarshalIndent(keepingFiles(categories), "", "    ")
	if err != nil {
		return fmt.Errorf("encoding categories: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
