package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"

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

	// Nor does the file panel or the rename preview give it to episode 1 for its name.
	first, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if path, _ := s.findEpisodeFile(ctx, series, first.ID); path != "" {
		t.Errorf("episode 1 was given %q", path)
	}
	if path, held := s.findEpisodeFile(ctx, series, second.ID); path != recorded || !slices.Equal(held, []int{second.ID}) {
		t.Errorf("episode 2: %q, %v", path, held)
	}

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

// A file of two episodes marked downloaded before paths were recorded is recorded on both, so that the scan keeps both.
func TestFilePanelRecordsEveryEpisodeOfAFile(t *testing.T) {
	s, series, season, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := db.AddEpisode(ctx, s.DB, season, 2, "Two", "2024-01-08", "", 30); err != nil {
		t.Fatal(err)
	}
	var ids []int
	for n := 1; n <= 2; n++ {
		episode, err := db.FindEpisode(ctx, s.DB, series.ID, 1, n)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.MarkEpisodeImported(ctx, s.DB, episode.ID, "720p"); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, episode.ID)
	}
	file := filepath.Join(seriesDir(series), "Show - S01E01E02.mkv")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	route := chi.NewRouteContext()
	route.URLParams.Add("id", strconv.Itoa(series.ID))
	route.URLParams.Add("episodeId", strconv.Itoa(ids[0]))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request = request.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route))
	response := httptest.NewRecorder()
	s.handleGetEpisodeFile(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body)
	}
	files, err := db.ListEpisodeFiles(ctx, s.DB, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Sorted(slices.Values(files[file]))
	if !slices.Equal(got, ids) {
		t.Errorf("recorded on %v, want %v", got, ids)
	}
}
