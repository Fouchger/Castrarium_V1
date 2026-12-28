package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// A delete which would take another title is refused with a reason, and
// removes nothing (#631).
func TestSharedFolderIsNotDeleted(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	root := t.TempDir()
	if _, err := db.AddRootFolder(ctx, s.DB, root, "tv"); err != nil {
		t.Fatal(err)
	}
	var profile int
	if err := s.DB.QueryRow(ctx, "SELECT id FROM quality_profile ORDER BY id LIMIT 1").Scan(&profile); err != nil {
		t.Fatal(err)
	}
	add := func(tmdbID int, title, folder string) models.SeriesLibraryEntry {
		series, err := db.AddSeriesToLibrary(ctx, s.DB, tmdbID, title, 2020, "", profile, root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(ctx, "UPDATE series_library SET folder_path = $1 WHERE id = $2", folder, series.ID); err != nil {
			t.Fatal(err)
		}
		return series
	}
	own := add(1, "Own", filepath.Join(root, "Own"))
	shared := add(2, "Shared", filepath.Join(root, "Both"))
	movie, err := db.AddMovieToLibrary(ctx, s.DB, 3, "Film", 2020, "", profile, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMovieLocation(ctx, s.DB, movie.ID, root, filepath.Join(root, "Both")); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, folder := range []string{"Own", "Both"} {
		file := filepath.Join(root, folder, "Show S01E01.mkv")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	kept := func(step string) {
		t.Helper()
		for _, file := range files {
			if _, err := os.Stat(file); err != nil {
				t.Errorf("%s: %v", step, err)
			}
		}
		for _, id := range []int{own.ID, shared.ID} {
			if _, err := db.GetSeriesLibraryEntry(ctx, s.DB, id); err != nil {
				t.Errorf("%s: series %d: %v", step, id, err)
			}
		}
	}
	refused := func(step string, handler http.HandlerFunc, r *http.Request) {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "not its own") {
			t.Errorf("%s: %d %s", step, w.Code, w.Body.String())
		}
		kept(step)
	}

	route := chi.NewRouteContext()
	route.URLParams.Add("id", strconv.Itoa(shared.ID))
	single := httptest.NewRequest(http.MethodDelete, "/?deleteFiles=true", nil)
	refused("delete", s.handleRemoveSeries, single.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route)))

	ids := "[" + strconv.Itoa(own.ID) + "," + strconv.Itoa(shared.ID) + "]"
	refused("bulk delete", s.handleDeleteSeriesBulk, httptest.NewRequest(http.MethodDelete, "/",
		strings.NewReader(`{"seriesIds":`+ids+`,"deleteFiles":true}`)))
	refused("delete series files", s.handleSeriesCommand, httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"name":"DeleteSeriesFiles","seriesIds":`+ids+`}`)))

	// Nor may Library Import delete a copy which shares a series folder.
	for _, path := range []string{filepath.Join(root, "Own"), filepath.Join(root, "Own", "Extras"), filepath.Dir(root)} {
		if s.deletableFolder(ctx, path) == nil {
			t.Errorf("deletableFolder(%q) allowed", path)
		}
	}
	if err := s.deletableFolder(ctx, filepath.Join(root, "Unused")); err != nil {
		t.Errorf("deletableFolder of an unused folder: %v", err)
	}

	// Nor may the movie take the series with it, or be given its folder.
	entry, err := db.GetMovieLibraryEntry(ctx, s.DB, movie.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"Both", "Own", ""} {
		entry.FolderPath = filepath.Join(root, folder)
		if folder == "" {
			entry.FolderPath = filepath.Dir(files[0])
		}
		if dir, err := s.ownMovieDir(ctx, entry); err == nil {
			t.Errorf("ownMovieDir(%q) allowed %s", folder, dir)
		}
	}
	for _, path := range []string{filepath.Join(root, "Own"), filepath.Join(root, "Own", "Film")} {
		if _, problem := s.newMoviePath(ctx, movie.ID, path); problem == "" {
			t.Errorf("newMoviePath(%q) allowed", path)
		}
	}
	if _, problem := s.newMoviePath(ctx, movie.ID, filepath.Join(root, "Film")); problem != "" {
		t.Errorf("newMoviePath of its own folder: %s", problem)
	}
}
