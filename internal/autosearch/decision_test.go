package autosearch

import (
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
)

const gib = int64(1) << 30

func found(title string, size int64, seeders int) Candidate {
	return Candidate{
		Release:     indexers.Release{Title: title, Size: size, Seeders: &seeders},
		IndexerName: "one", Protocol: models.IndexerProtocolTorrent, IndexerPriority: 25,
		MinimumSeeders: db.DefaultMinimumSeeders,
	}
}

// foundUnknownSeeders is found, but for a release whose seeders count isn't
// known at all -- e.g. a catalog definition with no real seeders selector
// (#528) -- rather than a known count of zero.
func foundUnknownSeeders(title string, size int64) Candidate {
	return Candidate{
		Release:     indexers.Release{Title: title, Size: size},
		IndexerName: "one", Protocol: models.IndexerProtocolTorrent, IndexerPriority: 25,
		MinimumSeeders: db.DefaultMinimumSeeders,
	}
}

func matrix() MovieContext {
	movie := models.MovieLibraryEntry{Title: "The Matrix", Year: 1999, TmdbID: 603, Profile: models.CutoffProfile("WEBDL-1080p")}
	return MovieContext{Movie: movie, Titles: []string{movie.Title, "Matrix"}, ImdbID: "tt0133093", OriginalLanguage: "en"}
}

func decideOne(m MovieContext, c Candidate) Decision { return Decide(m, []Candidate{c})[0] }

func TestDecideRejections(t *testing.T) {
	const good = "The.Matrix.1999.WEBDL-1080p.x264-GRP"
	file := func(quality string) MovieContext {
		m := matrix()
		m.File = &FileState{Quality: quality}
		return m
	}
	cases := []struct {
		name  string
		movie MovieContext
		c     Candidate
		want  []string
	}{
		{"approved", matrix(), found(good, 4*gib, 5), nil},
		{"below profile", matrix(), found("The.Matrix.1999.WEBRip.720p", gib, 5), []string{"WEBRip-720p is not wanted in profile"}},
		{"too few seeders", matrix(), found(good, gib, 4), []string{"Not enough seeders: 4. Minimum seeders: 5"}},
		{"unknown seeders", matrix(), foundUnknownSeeders(good, gib), []string{"Unknown seeders. Minimum seeders: 5"}},
		{"per-indexer minimum", matrix(), func() Candidate { c := found(good, gib, 9); c.MinimumSeeders = 10; return c }(),
			[]string{"Not enough seeders: 9. Minimum seeders: 10"}},
		{"cutoff met", file("Bluray-1080p"), found(good, gib, 5), []string{"Existing file meets cutoff: WEBDL-1080p"}},
		{"upgrade", file("HDTV-720p"), found(good, gib, 5), nil},
		{"proper of the file's quality", file("WEBDL-1080p"), found("The.Matrix.1999.PROPER.WEBDL-1080p", gib, 5), nil},
		{"raw disc", matrix(), found("The.Matrix.1999.1080p.Full.BluRay", gib, 5), []string{"Raw Bluray/DVD release"}},
		{"wrong year", matrix(), found("The.Matrix.2003.WEBDL-1080p", gib, 5),
			[]string{"Unknown Movie. Unable to match to correct movie using release title."}},
	}
	for _, c := range cases {
		if got := decideOne(c.movie, c.c).Rejections; !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecideWrongMovieAndIDs(t *testing.T) {
	m := matrix()
	m.Library = []models.MovieLibraryEntry{{Title: "The Matrix Reloaded", Year: 2003, TmdbID: 604}}
	d := decideOne(m, found("The.Matrix.Reloaded.2003.WEBDL-1080p", gib, 5))
	if d.MovieMatched || !slices.Equal(d.Rejections, []string{"Wrong movie"}) {
		t.Errorf("got %v %q", d.MovieMatched, d.Rejections)
	}
	byID := found("Matrix.Die.1999.WEBDL-1080p", gib, 5)
	byID.Release.ImdbID = "tt0133093"
	if d := decideOne(matrix(), byID); !d.Approved() {
		t.Errorf("a release with the movie's IMDb id: %q", d.Rejections)
	}
}

func TestDecideBlocklistQueueAndHistory(t *testing.T) {
	const title = "The.Matrix.1999.WEBDL-1080p.x264-GRP"
	m := matrix()
	m.Blocklist = []models.BlocklistedRelease{{SourceTitle: title, IndexerName: "one"}}
	if got := decideOne(m, found(title, gib, 5)).Rejections; !slices.Equal(got, []string{"Release is blocklisted"}) {
		t.Errorf("blocklisted: %q", got)
	}
	other := found(title, gib, 5)
	other.IndexerName = "two"
	if d := decideOne(m, other); !d.Approved() {
		t.Errorf("same title on another indexer: %q", d.Rejections)
	}
	// A known hash decides on its own.
	const hash = "0123456789abcdef0123456789abcdef01234567"
	m.Blocklist = []models.BlocklistedRelease{{SourceTitle: "x", TorrentHash: hash}}
	other.Release.MagnetURL = "magnet:?xt=urn:btih:" + hash
	if d := decideOne(m, other); d.Approved() {
		t.Error("the blocklisted torrent was approved")
	}

	m = matrix()
	m.Queued = &FileState{Quality: "Bluray-2160p"}
	if got := decideOne(m, found(title, gib, 5)).Rejections; !slices.Equal(got, []string{"Quality for release in queue already meets cutoff: Bluray-2160p"}) {
		t.Errorf("queued: %q", got)
	}

	m = matrix()
	m.File = &FileState{Quality: "HDTV-720p"}
	m.History = []models.DownloadHistoryEntry{
		{EventType: models.DownloadEventImported, SourceTitle: title, Quality: "HDTV-720p", TorrentHash: "a"},
		{EventType: models.DownloadEventGrabbed, SourceTitle: title, Quality: "WEBDL-1080p", TorrentHash: "a"},
	}
	if got := decideOne(m, found(title, gib, 5)).Rejections; !slices.Equal(got, []string{"Has same release name as a grabbed and imported release"}) {
		t.Errorf("already imported: %q", got)
	}
}

func TestDecideOrder(t *testing.T) {
	m := matrix()
	preferred := found("The.Matrix.1999.WEBDL-1080p.D", gib, 500)
	preferred.IndexerPriority = 1
	out := Decide(m, []Candidate{
		found("Another.Film.1999.Bluray-2160p", gib, 900),
		found("The.Matrix.1999.WEBDL-1080p.A", 2*gib, 5),
		found("The.Matrix.1999.WEBDL-1080p.B", 4*gib, 5),
		found("The.Matrix.1999.WEBDL-1080p.C", gib, 500),
		preferred,
		found("The.Matrix.1999.Bluray-2160p.E", gib, 1),
	})
	var got []string
	for _, d := range out {
		got = append(got, d.Release.Title[len(d.Release.Title)-1:])
	}
	// Quality, indexer priority, seeders, then size; unknown movies last.
	if want := []string{"E", "D", "C", "B", "A", "p"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
