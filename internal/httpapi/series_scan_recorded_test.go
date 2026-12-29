package httpapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

// A recorded file stays with its episode whatever numbers its name carries.
func TestScanKeepsRecordedFiles(t *testing.T) {
	s, series, season, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := db.AddEpisode(ctx, s.DB, season, 2, "Two", "2024-01-08", "", 30); err != nil {
		t.Fatal(err)
	}
	second, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// The name says episode 1, but the file is recorded on episode 2, as after a renumbering.
	recorded := write(filepath.Join(seriesDir(series), "Show - S01E01 720p.mkv"))
	if err := db.MarkEpisodeImported(ctx, s.DB, second.ID, "720p"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEpisodeFile(ctx, s.DB, second.ID, recorded, 1); err != nil {
		t.Fatal(err)
	}

	check := func(when, path string) {
		t.Helper()
		s.scanSeries(ctx, series)
		files, err := db.ListEpisodeFiles(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) != 1 || len(files[path]) != 1 || files[path][0] != second.ID {
			t.Errorf("%s: files %v, want %q on episode %d", when, files, path, second.ID)
		}
	}
	check("as recorded", recorded)

	// Another file of episode 1 is matched to it, and takes nothing from episode 2.
	moved := filepath.Join(seriesDir(series), "Season 1", filepath.Base(recorded))
	write(moved)
	if err := os.Remove(recorded); err != nil {
		t.Fatal(err)
	}
	check("moved", moved)

	other := write(filepath.Join(seriesDir(series), "Show - S01E01 1080p.mkv"))
	s.scanSeries(ctx, series)
	files, err := db.ListEpisodeFiles(ctx, s.DB, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files[moved]) != 1 || len(files[other]) != 1 || files[other][0] == second.ID {
		t.Errorf("with another file: %v", files)
	}
}
