package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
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

	handled, failed, _ := s.importSeasonPack(ctx, series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", false)
	if !handled || !failed {
		t.Errorf("automatic: handled, failed = %v, %v; want true, true", handled, failed)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("the file of unknown quality: %v", err)
	}
	if _, failed, _ := s.importSeasonPack(ctx, series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", true); failed {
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

// A pack which was imported, but whose torrent was not recategorized, is not
// reported as failed on the next run.
func TestSeasonPackAlreadyImported(t *testing.T) {
	s, series, _, _ := multiEpisodeSeries(t)
	pack := t.TempDir()
	download(t, pack, "Show.S01E03.1080p.WEB-DL.mkv")
	ctx := context.Background()
	for run := 1; run <= 2; run++ {
		if _, failed, _ := s.importSeasonPack(ctx, series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", false); failed {
			t.Fatalf("run %d failed", run)
		}
	}
}

// An episode with no file does not let a file of unknown quality, held by the
// other episode of the release, be replaced.
func TestImportKeepsUnknownQualityOfSecondEpisode(t *testing.T) {
	s, series, episodes, _ := multiEpisodeSeries(t)
	ctx := context.Background()
	for _, e := range episodes[:2] {
		if err := db.ClearEpisodeFile(ctx, s.DB, e.ID); err != nil {
			t.Fatal(err)
		}
	}
	held := unknownFile(t, s, series, episodes[1].ID)
	source := download(t, t.TempDir(), "Show.S01E01E02.1080p.WEB-DL.mkv")
	_, err := s.importEpisode(ctx, series, episodes[0].ID, source, "WEBDL-1080p", "Show.S01E01E02.1080p.WEB-DL", false)
	if !errors.Is(err, errUnknownQualityFile) {
		t.Fatalf("err = %v, want errUnknownQualityFile", err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("the file of unknown quality: %v", err)
	}
}

// monitorQbittorrent stands in for qBittorrent and its VPN, listing torrents.
func monitorQbittorrent(t *testing.T, torrents *[]qbittorrent.Torrent) *[]string {
	t.Helper()
	recategorized := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/setCategory":
			*recategorized = append(*recategorized, r.FormValue("hashes"))
			*torrents = slices.DeleteFunc(*torrents, func(torrent qbittorrent.Torrent) bool { return torrent.Hash == r.FormValue("hashes") })
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "test"})
		case "/api/v2/torrents/info":
			_ = json.NewEncoder(w).Encode(*torrents)
		case "/api/v2/app/preferences":
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(server.Close)
	client, healthy := qbittorrentClient, vpnTunnelHealthy
	t.Cleanup(func() { qbittorrentClient, vpnTunnelHealthy = client, healthy })
	vpnTunnelHealthy = func(context.Context) bool { return true }
	qbittorrentClient = func(ctx context.Context) (*qbittorrent.Client, error) {
		c := qbittorrent.NewClient(server.URL)
		return c, c.Login(ctx, "user", "pass")
	}
	return recategorized
}

// A grab records who chose the release, which decides what it may replace.
func TestGrabRecordsWhoChose(t *testing.T) {
	s, _, episodes, _ := multiEpisodeSeries(t)
	ctx := context.Background()
	torrents := []qbittorrent.Torrent{}
	monitorQbittorrent(t, &torrents)
	grabbed := func(hash, title string, byHand bool, grab func() error) {
		t.Helper()
		torrents = []qbittorrent.Torrent{{Hash: hash, Name: title, Category: sonarrDownloadCategory}}
		if err := grab(); err != nil {
			t.Fatal(err)
		}
		history, err := db.FindGrabbedHistoryByHash(ctx, s.DB, hash)
		if err != nil {
			t.Fatal(err)
		}
		if pickedByHand(history) != byHand {
			t.Errorf("%s: picked by hand = %v, want %v", title, !byHand, byHand)
		}
	}
	grabbed("aaa", "Automatic", false, func() error {
		return GrabEpisodeRelease(ctx, s.DB, episodes[0].ID, "magnet:?xt=urn:btih:aaa", "Automatic", "nobody")
	})
	grabbed("bbb", "Interactive", true, func() error {
		route := chi.NewRouteContext()
		route.URLParams.Add("id", strconv.Itoa(episodes[2].ID))
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
			`{"downloadUrl":"magnet:?xt=urn:btih:bbb","title":"Interactive","indexerName":"nobody"}`))
		w := httptest.NewRecorder()
		s.handleGrabEpisodeRelease(w, r.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route)))
		if w.Code >= 300 {
			return errors.New(w.Body.String())
		}
		return nil
	})
}

// A finished movie download replaces a file of unknown quality only when the
// release was picked by hand.
func TestMovieImportAndUnknownQuality(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	root := t.TempDir()
	profile, err := db.DefaultQualityProfileID(ctx, s.DB, models.MediaMovie)
	if err != nil {
		t.Fatal(err)
	}
	movie, err := db.AddMovieToLibrary(ctx, s.DB, 1, "Film", 2024, "", profile, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkMovieImported(ctx, s.DB, movie.ID, models.QualityUnknown); err != nil {
		t.Fatal(err)
	}
	source := download(t, t.TempDir(), "Film.2024.1080p.WEB-DL.mkv")
	torrents := []qbittorrent.Torrent{{Hash: "abc", Progress: 1, State: "uploading", ContentPath: source}}
	monitorQbittorrent(t, &torrents)
	quality := func(source string) string {
		t.Helper()
		if err := db.AddMovieHistory(ctx, s.DB, movie.ID, models.DownloadEventGrabbed, "Film.2024.1080p.WEB-DL",
			"WEBDL-1080p", "abc", "nobody", models.HistoryData{ReleaseSource: source}); err != nil {
			t.Fatal(err)
		}
		CheckCompletedDownloads(ctx, s.DB)
		got, err := db.GetMovieLibraryEntry(ctx, s.DB, movie.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.FileQuality
	}
	if got := quality(models.ReleaseSourceSearch); got != models.QualityUnknown {
		t.Errorf("automatic: quality = %s, want it unchanged", got)
	}
	if got := quality(models.ReleaseSourceInteractiveSearch); got != "WEBDL-1080p" {
		t.Errorf("picked by hand: quality = %s, want WEBDL-1080p", got)
	}
}

// A two-episode release refused for the second episode's unknown file does not
// stop either episode being picked by hand, and never replaces the pick.
func TestRefusedDownloadNeverReplacesHandPick(t *testing.T) {
	s, series, episodes, _ := multiEpisodeSeries(t)
	ctx := context.Background()
	for _, e := range episodes[:2] {
		if err := db.ClearEpisodeFile(ctx, s.DB, e.ID); err != nil {
			t.Fatal(err)
		}
	}
	unknownFile(t, s, series, episodes[1].ID)
	if err := db.MarkEpisodeImported(ctx, s.DB, episodes[1].ID, models.QualityUnknown); err != nil {
		t.Fatal(err)
	}
	downloads := t.TempDir()
	old := qbittorrent.Torrent{Hash: "old", Name: "Show.S01E01E02.720p.WEB-DL", Progress: 1, State: "uploading",
		ContentPath: download(t, downloads, "Show.S01E01E02.720p.WEB-DL.mkv")}
	torrents := []qbittorrent.Torrent{old}
	monitorQbittorrent(t, &torrents)
	if err := db.AddEpisodeDownloadHistory(ctx, s.DB, episodes[0].ID, models.DownloadEventGrabbed, old.Name, "WEBDL-720p",
		old.Hash, "nobody", models.HistoryData{ReleaseSource: models.ReleaseSourceSearch}); err != nil {
		t.Fatal(err)
	}
	CheckCompletedEpisodeDownloads(ctx, s.DB)

	if err := GrabEpisodeRelease(ctx, s.DB, episodes[0].ID, "magnet:?xt=urn:btih:old", old.Name, "nobody"); !errors.Is(err, ErrDuplicateGrab) {
		t.Errorf("automatic grab of the refused release: err = %v, want ErrDuplicateGrab", err)
	}
	grabByHand := func(episodeID int, hash, name string) {
		t.Helper()
		torrents = append(torrents, qbittorrent.Torrent{Hash: hash, Name: name})
		err := grabEpisode(ctx, s.DB, episodeID, "magnet:?xt=urn:btih:"+hash, name, "nobody", models.ReleaseSourceInteractiveSearch)
		if err != nil {
			t.Errorf("picking %s by hand: %v", name, err)
		}
	}
	grabByHand(episodes[0].ID, "one", "Show.S01E01.1080p.WEB-DL")
	grabByHand(episodes[1].ID, "two", "Show.S01E02.1080p.WEB-DL")
	torrents[len(torrents)-1].Progress = 1
	torrents[len(torrents)-1].State = "uploading"
	torrents[len(torrents)-1].ContentPath = download(t, downloads, "Show.S01E02.1080p.WEB-DL.mkv")
	for range 2 {
		CheckCompletedEpisodeDownloads(ctx, s.DB)
	}

	got, err := db.GetEpisodeByID(ctx, s.DB, episodes[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FileQuality != "WEBDL-1080p" {
		t.Errorf("quality of the hand-picked episode = %s, want WEBDL-1080p", got.FileQuality)
	}
}

// The same for a movie: the refused download does not block the pick, and is
// not imported over it.
func TestHandPickOfMovieAfterRefusedDownload(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	root := t.TempDir()
	profile, err := db.DefaultQualityProfileID(ctx, s.DB, models.MediaMovie)
	if err != nil {
		t.Fatal(err)
	}
	movie, err := db.AddMovieToLibrary(ctx, s.DB, 1, "Film", 2024, "", profile, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkMovieImported(ctx, s.DB, movie.ID, models.QualityUnknown); err != nil {
		t.Fatal(err)
	}
	downloads := t.TempDir()
	old := qbittorrent.Torrent{Hash: "old", Name: "Film.2024.720p.WEB-DL", Progress: 1, State: "uploading",
		ContentPath: download(t, downloads, "Film.2024.720p.WEB-DL.mkv")}
	torrents := []qbittorrent.Torrent{old}
	monitorQbittorrent(t, &torrents)
	if err := db.AddMovieHistory(ctx, s.DB, movie.ID, models.DownloadEventGrabbed, old.Name, "WEBDL-720p",
		old.Hash, "nobody", models.HistoryData{ReleaseSource: models.ReleaseSourceSearch}); err != nil {
		t.Fatal(err)
	}
	CheckCompletedDownloads(ctx, s.DB)

	picked := qbittorrent.Torrent{Hash: "new", Name: "Film.2024.1080p.WEB-DL"}
	torrents = append(torrents, picked)
	err = GrabMovieRelease(ctx, s.DB, movie.ID, models.ReleaseGrab{
		DownloadURL: "magnet:?xt=urn:btih:new", Title: picked.Name, IndexerName: "nobody", InfoHash: picked.Hash,
		Data: models.HistoryData{ReleaseSource: models.ReleaseSourceInteractiveSearch},
	})
	if err != nil {
		t.Fatalf("picked by hand: %v", err)
	}
	torrents[len(torrents)-1] = qbittorrent.Torrent{Hash: "new", Name: picked.Name, Progress: 1, State: "uploading",
		ContentPath: download(t, downloads, "Film.2024.1080p.WEB-DL.mkv")}
	for range 2 {
		CheckCompletedDownloads(ctx, s.DB)
	}

	got, err := db.GetMovieLibraryEntry(ctx, s.DB, movie.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FileQuality != "WEBDL-1080p" {
		t.Errorf("quality = %s, want WEBDL-1080p", got.FileQuality)
	}
}
