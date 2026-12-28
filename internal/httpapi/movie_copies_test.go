package httpapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameAsVersion(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Heat (1995)")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Heat.1080p.mkv", "Heat.1080p.en.srt", "poster.jpg"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Version 2's name is taken.
	if err := os.Mkdir(folder+" (Version 2)", 0o755); err != nil {
		t.Fatal(err)
	}

	got, version, err := renameAsVersion(folder, 2)
	if err != nil || version != 3 || got != folder+" (Version 3)" {
		t.Fatalf("got %q, %d, %v", got, version, err)
	}
	for _, name := range []string{"Heat.1080p (Version 3).mkv", "Heat.1080p (Version 3).en.srt", "poster.jpg"} {
		if _, err := os.Stat(filepath.Join(got, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSortCopies(t *testing.T) {
	copies := []movieCopy{
		{Path: "sd", Quality: "DVD", FileSize: 900},
		{Path: "small", Quality: "Bluray-1080p", FileSize: 1},
		{Path: "uhd", Quality: "WEBDL-2160p", FileSize: 5},
		{Path: "big", Quality: "Bluray-1080p", FileSize: 2},
	}
	sortCopies(copies)
	for i, want := range []string{"uhd", "big", "small", "sd"} {
		if copies[i].Path != want {
			t.Fatalf("position %d is %q, want %q", i, copies[i].Path, want)
		}
	}
}
