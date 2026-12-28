package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// unknownFile gives episode three a file whose name says nothing of its
// quality.
func unknownFile(t *testing.T, s *Server, series models.SeriesLibraryEntry, episodeID int) string {
	t.Helper()
	path := download(t, filepath.Join(seriesDir(series), "Season 1"), "Show S01E03.mkv")
	if err := db.SetEpisodeFile(context.Background(), s.DB, episodeID, path, 4); err != nil {
		t.Fatal(err)
	}
	return path
}

// Only a release picked by hand replaces a file of unknown quality (#635).
func TestImportKeepsUnknownQualityFile(t *testing.T) {
	s, series, episodes, _ := multiEpisodeSeries(t)
	held := unknownFile(t, s, series, episodes[2].ID)
	source := download(t, t.TempDir(), "Show.S01E03.1080p.WEB-DL.mkv")
	ctx := context.Background()

	_, err := s.importEpisode(ctx, series, episodes[2].ID, source, "WEBDL-1080p", "Show.S01E03.1080p.WEB-DL", false)
	if !errors.Is(err, errUnknownQualityFile) {
		t.Fatalf("err = %v, want errUnknownQualityFile", err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("the file of unknown quality: %v", err)
	}
	if _, err := s.importEpisode(ctx, series, episodes[2].ID, source, "WEBDL-1080p", "Show.S01E03.1080p.WEB-DL", true); err != nil {
		t.Fatalf("a release picked by hand: %v", err)
	}
}

func TestSeasonPackAndUnknownQuality(t *testing.T) {
	s, series, episodes, _ := multiEpisodeSeries(t)
	held := unknownFile(t, s, series, episodes[2].ID)
	pack := t.TempDir()
	download(t, pack, "Show.S01E03.1080p.WEB-DL.mkv")
	ctx := context.Background()

	handled, failed := s.importSeasonPack(ctx, series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", false)
	if !handled || !failed {
		t.Errorf("automatic: handled, failed = %v, %v; want true, true", handled, failed)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("the file of unknown quality: %v", err)
	}
	if _, failed := s.importSeasonPack(ctx, series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", true); failed {
		t.Error("a pack picked by hand was not imported")
	}
}

func TestPickedByHand(t *testing.T) {
	for source, want := range map[string]bool{
		"": false, models.ReleaseSourceSearch: false, models.ReleaseSourceUserInvokedSearch: false,
		models.ReleaseSourceInteractiveSearch: true,
	} {
		grab := models.DownloadHistoryEntry{Data: models.HistoryData{ReleaseSource: source}}
		if got := pickedByHand(grab); got != want {
			t.Errorf("pickedByHand(%q) = %v, want %v", source, got, want)
		}
	}
}
