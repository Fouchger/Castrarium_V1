package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

// A finished download that is a single file, or a folder with no episode
// names, is left to the single-file import.
func TestImportSeasonPackLeavesOtherDownloads(t *testing.T) {
	s := &Server{}
	dir := t.TempDir()
	file := filepath.Join(dir, "Show.S01E01.mkv")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "movie.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, other, filepath.Join(dir, "missing")} {
		if handled, _, _ := s.importSeasonPack(context.Background(), models.SeriesLibraryEntry{}, path, "Unknown", "", false); handled {
			t.Errorf("importSeasonPack(%s) handled a download that is not a season pack", path)
		}
	}
}
