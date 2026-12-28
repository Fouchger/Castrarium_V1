package grabber

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
)

func TestShareLimitAction(t *testing.T) {
	downloads := []string{"/data/downloads/radarr/download"}
	library := []string{"/data/movies"}
	file := "/data/downloads/radarr/download/Film.2024.mkv"
	remove := db.TrackerRule{ShareLimitAction: db.ShareLimitActionRemove}
	for _, test := range []struct {
		name    string
		rule    db.TrackerRule
		torrent finishedTorrent
		want    shareAction
	}{
		{"pause rule", db.TrackerRule{ShareLimitAction: db.ShareLimitActionPause},
			finishedTorrent{contentPath: file, imported: true}, pauseTorrent},
		{"imported download", remove, finishedTorrent{contentPath: file, imported: true}, removeWithData},
		{"not yet imported", remove, finishedTorrent{contentPath: file}, pauseTorrent},
		{"cross-seeded", remove, finishedTorrent{contentPath: file, imported: true, shared: true}, removeKeepData},
		// A torrent moved into the library by an earlier version.
		{"data in a root folder", remove,
			finishedTorrent{contentPath: "/data/movies/Film (2024)/Film (2024).mkv", imported: true}, removeKeepData},
		{"data outside the download folders", remove,
			finishedTorrent{contentPath: "/data/media/Film (2024).mkv", imported: true}, removeKeepData},
		{"path escaping the download folder", remove,
			finishedTorrent{contentPath: "/data/downloads/radarr/download/../../../movies/Film.mkv", imported: true}, removeKeepData},
		{"no content path", remove, finishedTorrent{imported: true}, removeKeepData},
	} {
		if got := shareLimitAction(test.rule, test.torrent, downloads, library); got != test.want {
			t.Errorf("%s: action = %d, want %d", test.name, got, test.want)
		}
	}
}

// A torrent whose folder holds a root folder would take the library with it.
func TestShareLimitActionRootFolderInsideContent(t *testing.T) {
	got := shareLimitAction(db.TrackerRule{ShareLimitAction: db.ShareLimitActionRemove},
		finishedTorrent{contentPath: "/data/downloads", imported: true},
		[]string{"/data/downloads"}, []string{"/data/downloads/movies"})
	if got != removeKeepData {
		t.Errorf("action = %d, want %d", got, removeKeepData)
	}
}
