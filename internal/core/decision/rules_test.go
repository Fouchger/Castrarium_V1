package decision

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/core/media"
	"github.com/Fouchger/Castrarium/internal/core/release"
	"github.com/Fouchger/Castrarium/internal/models"
)

var now = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

// snapshot is a series of two aired, monitored episodes without files, wanting 720p to 1080p.
func snapshot() Snapshot {
	item := func(q string) models.QualityItem { return models.QualityItem{Quality: q, Allowed: q != "SDTV"} }
	return Snapshot{
		Items: []Item{
			{ID: 1, AirDate: "2026-01-01", Runtime: 45, Monitored: true},
			{ID: 2, AirDate: "2026-01-08", Runtime: 45, Monitored: true},
		},
		Profile: models.QualityProfile{UpgradeAllowed: true, Cutoff: "WEBDL-1080p",
			Items: []models.QualityItem{item("SDTV"), item("HDTV-720p"), item("WEBDL-1080p")}},
		Delay:    models.DelayProfile{EnableTorrent: true, PreferredProtocol: models.IndexerProtocolTorrent},
		Indexers: map[int]IndexerSettings{1: {Name: "a", Protocol: models.IndexerProtocolTorrent, Priority: 25, MinimumSeeders: 1}},
		Settings: Settings{PropersAndRepacks: "preferAndUpgrade", SeasonPackUpgrade: "all"},
		Now:      now,
	}
}

func candidate(title string, seeders int, episodes ...int) Candidate {
	parsed, _ := release.ParseSeries(title)
	return Candidate{
		Indexer: Indexer{ID: 1, Title: title, Size: 1 << 30, Seeders: &seeders, PublishDate: now.Add(-time.Hour)},
		Parsed:  parsed,
		Target:  media.Target{Kind: media.Series, SeriesID: 1, EpisodeIDs: episodes},
	}
}

func TestRules(t *testing.T) {
	const good = "Show.S01E01.720p.HDTV.x264-GRP"
	const pack = "Show.S01.720p.HDTV.x264-GRP"
	hd := File{Quality: "HDTV-720p"}
	for name, test := range map[string]struct {
		change func(*Snapshot, *Candidate)
		title  string
		want   string // part of the reason, "" when approved
	}{
		"approved":       {title: good},
		"quality":        {title: "Show.S01E01.HDTV.x264-GRP", want: "not wanted"},
		"no seeders":     {title: good, change: func(_ *Snapshot, c *Candidate) { c.Indexer.Seeders = nil }, want: "unknown seeders"},
		"same quality":   {title: good, change: func(s *Snapshot, _ *Candidate) { s.Items[0].File = &hd }, want: "equal or higher preference"},
		"proper":         {title: "Show.S01E01.PROPER.720p.HDTV.x264-GRP", change: func(s *Snapshot, _ *Candidate) { s.Items[0].File = &hd }},
		"queued":         {title: good, change: func(s *Snapshot, _ *Candidate) { s.Items[0].Queued = &hd }, want: "in the queue"},
		"unmonitored":    {title: good, change: func(s *Snapshot, _ *Candidate) { s.Items[0].Monitored = false }, want: "not monitored"},
		"asked for":      {title: good, change: func(s *Snapshot, _ *Candidate) { s.Items[0].Monitored, s.UserInvoked = false, true }},
		"pack, unaired":  {title: pack, change: func(s *Snapshot, _ *Candidate) { s.Items[1].AirDate = "2027-01-01" }, want: "have aired"},
		"pack, one file": {title: pack, change: func(s *Snapshot, _ *Candidate) { s.Items[0].File = &hd }, want: "improves 1 of 2"},
		"pack, any": {title: pack, change: func(s *Snapshot, _ *Candidate) {
			s.Items[0].File, s.Settings.SeasonPackUpgrade = &hd, "any"
		}},
		"blocklisted": {title: good, change: func(s *Snapshot, _ *Candidate) {
			s.Blocklist = []models.BlocklistedRelease{{SourceTitle: good, IndexerName: "a"}}
		}, want: "blocklisted"},
		"no space": {title: good, change: func(s *Snapshot, _ *Candidate) { s.FreeSpace = 1 << 20 }, want: "disk space"},
		"delayed":  {title: good, change: func(s *Snapshot, _ *Candidate) { s.Delay.TorrentDelay = 120 }, want: "waiting"},
		"imported under another quality": {title: good, change: func(s *Snapshot, _ *Candidate) {
			s.Items[0].File = &File{Quality: "SDTV"}
			s.History = []models.DownloadHistoryEntry{
				{EpisodeID: 1, EventType: models.DownloadEventImported, Quality: "SDTV", TorrentHash: "h"},
				{EpisodeID: 1, EventType: models.DownloadEventGrabbed, Quality: "HDTV-720p", TorrentHash: "h", SourceTitle: good},
			}
		}, want: "already grabbed"},
	} {
		s := snapshot()
		episodes := []int{1}
		if test.title == pack {
			episodes = []int{1, 2}
		}
		c := candidate(test.title, 5, episodes...)
		if test.change != nil {
			test.change(&s, &c)
		}
		d := Judge(s, c, nil)
		var reasons []string
		for _, r := range d.Rejections {
			reasons = append(reasons, r.Reason)
		}
		got := strings.Join(reasons, "; ")
		if d.Approved() != (test.want == "") || !strings.Contains(got, test.want) {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
		if name == "delayed" && !d.Rejections[0].Temporary {
			t.Errorf("a delay must be temporary")
		}
	}
}

func TestUnmatchedIsNotApproved(t *testing.T) {
	d := Judge(snapshot(), Candidate{}, nil)
	if d.Approved() || len(d.Rejections) != 1 {
		t.Errorf("%+v", d)
	}
}

// Best quality, then most seeders, and nothing taken twice.
func TestOrderAndTake(t *testing.T) {
	s := snapshot()
	var decisions []Decision
	for _, c := range []Candidate{
		candidate("Show.S01E01.720p.HDTV.x264-A", 100, 1),
		candidate("Show.S01E01.1080p.WEB-DL.x264-B", 2, 1),
		candidate("Show.S01E01.1080p.WEB-DL.x264-C", 9, 1),
		candidate("Show.S01E02.720p.HDTV.x264-D", 3, 2),
		candidate("Show.S01E02.1080p.WEB-DL.x264-E", 0, 2),
	} {
		decisions = append(decisions, Judge(s, c, nil))
	}
	Order(s, decisions)
	var taken []string
	for _, d := range Take(decisions) {
		title := d.Candidate.Indexer.Title
		taken = append(taken, title[len(title)-1:])
	}
	if !slices.Equal(taken, []string{"C", "D"}) {
		t.Errorf("taken %v", taken)
	}
}
