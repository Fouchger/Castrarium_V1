package qbittorrent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdvancedBackupPreferences(t *testing.T) {
	def := DefaultAdvancedSettings()
	s := def
	s.TorrentBackupDirectory = "/data/copies"
	s.FinishedTorrentBackupDirectory = ""

	prefs := s.toPreferences()
	for key, want := range map[string]interface{}{
		"torrent_files_backup_enabled":              true,
		"torrent_files_backup_dir":                  "/data/copies",
		"torrent_files_finished_backup_dir_enabled": false,
		"export_dir": "/data/copies",
	} {
		if prefs[key] != want {
			t.Errorf("%s = %v, want %v", key, prefs[key], want)
		}
	}

	read := func(prefs map[string]interface{}) string {
		return fromPreferences(prefs, def).TorrentBackupDirectory
	}
	for name, tc := range map[string]struct {
		prefs map[string]interface{}
		want  string
	}{
		"5.3 enabled":       {map[string]interface{}{"torrent_files_backup_enabled": true, "torrent_files_backup_dir": "/data/a"}, "/data/a"},
		"5.3 untouched":     {map[string]interface{}{"torrent_files_backup_enabled": false, "torrent_files_backup_dir": "backup"}, ""},
		"5.3 seeded, off":   {map[string]interface{}{"torrent_files_backup_enabled": false, "torrent_files_backup_dir": "/data/a"}, "/data/a"},
		"older than 5.3":    {map[string]interface{}{"export_dir": "/data/b"}, "/data/b"},
		"neither, use ours": {map[string]interface{}{}, def.TorrentBackupDirectory},
	} {
		if got := read(tc.prefs); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestSeedIntoConfigEnablesBackups(t *testing.T) {
	conf := filepath.Join(t.TempDir(), "qBittorrent.conf")
	if err := os.WriteFile(conf, []byte("[BitTorrent]\nSession\\TorrentBackupEnabled=false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SeedIntoConfig(conf, DefaultAdvancedSettings()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Session\FinishedTorrentBackupDirectoryEnabled=true`, `Session\TorrentBackupEnabled=false`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config is missing %s:\n%s", want, data)
		}
	}
}

func TestSeedIntoConfigSavingManagement(t *testing.T) {
	conf := filepath.Join(t.TempDir(), "qBittorrent.conf")
	if err := os.WriteFile(conf, []byte("[BitTorrent]\nSession\\DisableAutoTMMByDefault=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SeedIntoConfig(conf, DefaultAdvancedSettings()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`Session\DisableAutoTMMByDefault=true`, // already chosen, so kept
		`Session\DisableAutoTMMTriggers\CategoryChanged=false`,
		`Session\DisableAutoTMMTriggers\DefaultSavePathChanged=false`,
		`Session\DisableAutoTMMTriggers\CategorySavePathChanged=false`,
		`Session\UseCategoryPathsInManualMode=true`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config is missing %s:\n%s", want, data)
		}
	}
}
