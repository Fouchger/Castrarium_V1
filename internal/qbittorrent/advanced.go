// Advanced WebUI/path settings. Changing them once qbittorrent is already
// running goes through its own documented WebUI setPreferences API rather
// than hand-editing qBittorrent.conf, to avoid re-guessing its on-disk
// format a second time (see the credentials bug this package's git history
// fixed). But — like the WebUI login credentials (SetWebUICredentials) —
// this app's shipped defaults are also pre-seeded directly into the file
// the first time qBittorrent credentials are saved (see SeedIntoConfig),
// so a fresh install needs no separate manual trip through the Advanced
// Settings page to match the real, working config this app replicates.
package qbittorrent

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// AdvancedSettings is the subset of qBittorrent's own preferences this app
// lets a user tune beyond the WebUI login credentials: the reverse-proxy/LAN
// auth toggles and the on-disk download paths, confirmed against a real,
// working qBittorrent.conf.
type AdvancedSettings struct {
	// AuthSubnetWhitelist/AuthSubnetWhitelistEnabled let requests from the
	// listed CIDR ranges (the user's own LAN) skip WebUI login entirely.
	AuthSubnetWhitelist        string `json:"authSubnetWhitelist"`
	AuthSubnetWhitelistEnabled bool   `json:"authSubnetWhitelistEnabled"`
	// LocalHostAuth, when false, skips WebUI login for requests from
	// qbittorrent's own loopback (useful when something inside the same
	// container/network calls its WebUI API without wanting to log in).
	LocalHostAuth bool `json:"localHostAuth"`
	// HostHeaderValidation, when false, stops qbittorrent rejecting WebUI
	// requests whose Host header isn't exactly "localhost" or its own
	// configured domain — needed whenever it's reached through a reverse
	// proxy, which is how Castrarium's own UI reaches it.
	HostHeaderValidation bool `json:"hostHeaderValidation"`

	DefaultSavePath                string `json:"defaultSavePath"`
	TempPath                       string `json:"tempPath"`
	FinishedTorrentBackupDirectory string `json:"finishedTorrentBackupDirectory"`
	TorrentBackupDirectory         string `json:"torrentBackupDirectory"`
}

// DefaultAdvancedSettings mirrors the paths from a real, working
// qBittorrent.conf, used both as this app's shipped defaults and as the
// fallback whenever qbittorrent can't currently be reached to read its live
// values (not running yet, wrong credentials, etc.). No network may skip the
// WebUI login unless the user adds it.
func DefaultAdvancedSettings() AdvancedSettings {
	return AdvancedSettings{
		AuthSubnetWhitelist:            "",
		AuthSubnetWhitelistEnabled:     false,
		LocalHostAuth:                  false,
		HostHeaderValidation:           true,
		DefaultSavePath:                "/data/downloads/torrents/others/",
		TempPath:                       "/data/downloads/torrents/incomplete/",
		FinishedTorrentBackupDirectory: "/data/downloads/torrents/indexes/completed",
		TorrentBackupDirectory:         "/data/downloads/torrents/indexes",
	}
}

// toPreferences converts s into the JSON keys qBittorrent's own
// /api/v2/app/setPreferences endpoint expects (see
// https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0)#set-application-preferences).
func (s AdvancedSettings) toPreferences() map[string]interface{} {
	return map[string]interface{}{
		"web_ui_auth_subnet_whitelist_enabled":  s.AuthSubnetWhitelistEnabled,
		"web_ui_auth_subnet_whitelist":          s.AuthSubnetWhitelist,
		"bypass_local_auth":                     !s.LocalHostAuth,
		"web_ui_host_header_validation_enabled": s.HostHeaderValidation,
		"save_path":                             s.DefaultSavePath,
		"temp_path_enabled":                     s.TempPath != "",
		"temp_path":                             s.TempPath,

		// qBittorrent 5.3 renamed the .torrent copy preferences and gave each
		// its own switch. Both names are sent, as each version ignores the
		// ones it doesn't know.
		"torrent_files_backup_enabled":              s.TorrentBackupDirectory != "",
		"torrent_files_backup_dir":                  s.TorrentBackupDirectory,
		"torrent_files_finished_backup_dir_enabled": s.FinishedTorrentBackupDirectory != "",
		"torrent_files_finished_backup_dir":         s.FinishedTorrentBackupDirectory,
		"export_dir":                                s.TorrentBackupDirectory,
		"export_dir_fin":                            s.FinishedTorrentBackupDirectory,
	}
}

// backupDir reads one .torrent copy folder: from the 5.3 preference and its
// switch if qbittorrent has them, else from the older one. A switched-off
// folder reads as empty, unless a path is waiting to be switched on: this
// app used to seed the path alone, so saving the form must be able to enable
// it. "backup" is qbittorrent's own untouched default.
func backupDir(prefs map[string]interface{}, dirKey, enabledKey, oldKey, def string) string {
	dir, ok := prefs[dirKey].(string)
	if !ok {
		return prefString(prefs, oldKey, def)
	}
	if !prefBool(prefs, enabledKey, false) && dir == "backup" {
		return ""
	}
	return dir
}

// fromPreferences reads back the subset of qBittorrent's
// /api/v2/app/preferences response this package cares about, falling back
// to def for any key that's missing or the wrong type.
func fromPreferences(prefs map[string]interface{}, def AdvancedSettings) AdvancedSettings {
	return AdvancedSettings{
		AuthSubnetWhitelist:        prefString(prefs, "web_ui_auth_subnet_whitelist", def.AuthSubnetWhitelist),
		AuthSubnetWhitelistEnabled: prefBool(prefs, "web_ui_auth_subnet_whitelist_enabled", def.AuthSubnetWhitelistEnabled),
		LocalHostAuth:              !prefBool(prefs, "bypass_local_auth", !def.LocalHostAuth),
		HostHeaderValidation:       prefBool(prefs, "web_ui_host_header_validation_enabled", def.HostHeaderValidation),
		DefaultSavePath:            prefString(prefs, "save_path", def.DefaultSavePath),
		TempPath:                   prefString(prefs, "temp_path", def.TempPath),
		FinishedTorrentBackupDirectory: backupDir(prefs, "torrent_files_finished_backup_dir", "torrent_files_finished_backup_dir_enabled",
			"export_dir_fin", def.FinishedTorrentBackupDirectory),
		TorrentBackupDirectory: backupDir(prefs, "torrent_files_backup_dir", "torrent_files_backup_enabled",
			"export_dir", def.TorrentBackupDirectory),
	}
}

func prefString(prefs map[string]interface{}, key, def string) string {
	if v, ok := prefs[key].(string); ok {
		return v
	}
	return def
}

func prefBool(prefs map[string]interface{}, key string, def bool) bool {
	if v, ok := prefs[key].(bool); ok {
		return v
	}
	return def
}

// SeedIntoConfig pre-seeds s directly into qBittorrent.conf — one key at a
// time, and only when that key isn't already present — so a fresh install
// starts out matching the real, working config this app replicates without
// anyone having to separately visit the Advanced Settings page first. Never
// overwrites a key that's already there: once qbittorrent itself has
// written a value (or a user has changed one via the live API), this must
// not clobber it. Also sets LegalNotice/Accepted so qbittorrent doesn't
// show its EULA prompt on first login.
//
// Like SetWebUICredentials, only safe to call while qbittorrent is not
// running.
func SeedIntoConfig(confPath string, s AdvancedSettings) error {
	existing, err := os.ReadFile(confPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %w", confPath, err)
	}

	var lines []string
	if len(existing) > 0 {
		lines = strings.Split(strings.TrimRight(string(existing), "\n"), "\n")
	}

	lines = setINIKeyIfAbsent(lines, "WebUI", "AuthSubnetWhitelist", s.AuthSubnetWhitelist)
	lines = setINIKeyIfAbsent(lines, "WebUI", "AuthSubnetWhitelistEnabled", strconv.FormatBool(s.AuthSubnetWhitelistEnabled))
	lines = setINIKeyIfAbsent(lines, "WebUI", "LocalHostAuth", strconv.FormatBool(s.LocalHostAuth))
	lines = setINIKeyIfAbsent(lines, "WebUI", "HostHeaderValidation", strconv.FormatBool(s.HostHeaderValidation))

	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DefaultSavePath`, s.DefaultSavePath)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TempPath`, s.TempPath)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TempPathEnabled`, strconv.FormatBool(s.TempPath != ""))
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\FinishedTorrentBackupDirectory`, s.FinishedTorrentBackupDirectory)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TorrentBackupDirectory`, s.TorrentBackupDirectory)
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\FinishedTorrentBackupDirectoryEnabled`, strconv.FormatBool(s.FinishedTorrentBackupDirectory != ""))
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\TorrentBackupEnabled`, strconv.FormatBool(s.TorrentBackupDirectory != ""))

	// Saving Management: torrents follow their category's folder (qbittorrent
	// defaults to manual) and are relocated when the category or a save path
	// changes.
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DisableAutoTMMByDefault`, "false")
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DisableAutoTMMTriggers\CategoryChanged`, "false")
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DisableAutoTMMTriggers\DefaultSavePathChanged`, "false")
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\DisableAutoTMMTriggers\CategorySavePathChanged`, "false")
	lines = setINIKeyIfAbsent(lines, "BitTorrent", `Session\UseCategoryPathsInManualMode`, "true")

	lines = setINIKeyIfAbsent(lines, "LegalNotice", "Accepted", "true")

	if err := os.MkdirAll(filepath.Dir(confPath), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(confPath), err)
	}
	if err := os.WriteFile(confPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", confPath, err)
	}
	return nil
}
