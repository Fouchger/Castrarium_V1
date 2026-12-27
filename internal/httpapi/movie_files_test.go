package httpapi

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestPlanMovieFiles(t *testing.T) {
	read := &models.MediaInfo{}
	records := []models.MovieFile{
		{ID: 1, RelativePath: "same.mkv", Size: 10, MediaInfo: read},
		{ID: 2, RelativePath: "old name.mkv", Size: 20, MediaInfo: read},
		{ID: 3, RelativePath: "deleted.mkv", Size: 30, MediaInfo: read},
		{ID: 4, RelativePath: "replaced.mkv", Size: 40, MediaInfo: read},
		{ID: 5, RelativePath: "unread.mkv", Size: 50},
	}
	videos := []movieFile{
		{RelativePath: "same.mkv", Size: 10}, {RelativePath: "new name.mkv", Size: 20},
		{RelativePath: "replaced.mkv", Size: 41}, {RelativePath: "unread.mkv", Size: 50},
		{RelativePath: "other.mkv", Size: 60},
	}
	gone, changed, unmapped := planMovieFiles(records, videos)
	if len(gone) != 1 || gone[0].ID != 3 {
		t.Errorf("gone = %+v", gone)
	}
	ids := []int{}
	for _, f := range changed {
		ids = append(ids, f.ID)
		if f.ID == 2 && (f.RelativePath != "new name.mkv" || f.MediaInfo == nil) {
			t.Errorf("a renamed file keeps its record: %+v", f)
		}
		if f.ID == 4 && (f.Size != 41 || f.MediaInfo != nil) {
			t.Errorf("a changed file is read again: %+v", f)
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int{2, 4, 5}) {
		t.Errorf("changed = %v", ids)
	}
	if len(unmapped) != 1 || unmapped[0].RelativePath != "other.mkv" {
		t.Errorf("unmapped = %+v", unmapped)
	}
}

func TestManualImportItems(t *testing.T) {
	items := manualImportItems(
		[]models.MovieFile{{ID: 7, RelativePath: "main.mkv", Quality: "Bluray-1080p"}},
		[]movieFile{{RelativePath: "main.mkv"}, {RelativePath: "extra.mkv", Size: 5}})
	if len(items) != 2 || items[0].MovieFileID != 7 || items[1].MovieFileID != 0 ||
		items[1].Quality != models.QualityUnknown || items[1].Languages[0].Name != "Unknown" {
		t.Errorf("items = %+v", items)
	}
}

func TestMovieFileEdit(t *testing.T) {
	f := models.MovieFile{Quality: "DVD", ReleaseGroup: "A", LanguageIDs: []int{1}}
	quality, group, flags := "WEBDL-1080p", "", 33
	if err := (movieFileEdit{Quality: &quality, ReleaseGroup: &group, IndexerFlags: &flags}).apply(&f); err != nil {
		t.Fatal(err)
	}
	if f.Quality != quality || f.ReleaseGroup != "" || f.IndexerFlags != 33 || !slices.Equal(f.LanguageIDs, []int{1}) {
		t.Errorf("file = %+v", f)
	}
	bad, none, unknown := "Great", []int{}, 64
	for _, edit := range []movieFileEdit{{Quality: &bad}, {Languages: &none}, {IndexerFlags: &unknown}} {
		if edit.apply(&f) == nil {
			t.Errorf("%+v should be refused", edit)
		}
	}
}

func TestMovieCommandResult(t *testing.T) {
	wait := func(id int) movieCommand {
		for range 500 {
			for _, c := range movieCommandList() {
				if c.ID == id && c.Status != "started" {
					return c
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("command did not finish")
		return movieCommand{}
	}
	ok := wait(runMovieCommand("RefreshMovie", []int{1}, func(_ context.Context, progress func(string)) (string, error) {
		progress("Scanning disk for X")
		return "", nil
	}))
	if ok.Status != "completed" || ok.Message != "Completed" {
		t.Errorf("command = %+v", ok)
	}
	failed := wait(runMovieCommand("RefreshMovie", []int{1}, func(context.Context, func(string)) (string, error) {
		return "", errors.New("Couldn't refresh info for X")
	}))
	if failed.Status != "failed" || failed.Message != "Couldn't refresh info for X" {
		t.Errorf("command = %+v", failed)
	}
}
