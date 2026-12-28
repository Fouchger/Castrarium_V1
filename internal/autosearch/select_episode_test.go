package autosearch

import (
	"slices"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestEpisodeMatches(t *testing.T) {
	cases := []struct {
		name                    string
		season, episode         int
		releaseTitle            string
		wantMatched, wantIsPack bool
	}{
		{"single episode", 1, 2, "Severance.S01E02.1080p.WEB-DL-GROUP", true, false},
		{"wrong episode", 1, 2, "Severance.S01E03.1080p.WEB-DL-GROUP", false, false},
		{"season pack", 1, 2, "Severance.S01.COMPLETE.1080p.WEB-DL-GROUP", true, true},
		{"wrong season pack", 2, 2, "Severance.S01.COMPLETE.1080p.WEB-DL-GROUP", false, true},
		{"no marker at all", 1, 2, "Severance.1080p.WEB-DL-GROUP", false, false},
	}
	for _, c := range cases {
		matched, isPack := episodeMatches(c.season, c.episode, c.releaseTitle)
		if matched != c.wantMatched || isPack != c.wantIsPack {
			t.Errorf("%s: episodeMatches(%d, %d, %q) = (%v, %v), want (%v, %v)",
				c.name, c.season, c.episode, c.releaseTitle, matched, isPack, c.wantMatched, c.wantIsPack)
		}
	}
}

func episodeContext() EpisodeContext {
	e := models.Episode{SeriesTitle: "Severance", SeasonNumber: 1, EpisodeNumber: 2, AirDate: "2022-02-25", Profile: models.CutoffProfile("Unknown")}
	return EpisodeContext{Episode: e, Season: []models.Episode{e}}
}

// #528: an episode release with no known seeder count is rejected, same as
// for a movie (decision_test.go's "unknown seeders" case).
func TestDecideEpisodeUnknownSeeders(t *testing.T) {
	got := DecideEpisode(episodeContext(), []Candidate{foundUnknownSeeders("Severance.S01E02.1080p.WEB-DL-GROUP", gib)})[0].Rejections
	if want := []string{"Unknown seeders. Minimum seeders: 5"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecideEpisodePrefersSingleEpisodeOverLargerPack(t *testing.T) {
	out := DecideEpisode(episodeContext(), []Candidate{
		found("Severance.S01.COMPLETE.1080p.WEB-DL-GROUP", 20*gib, 50), // larger, but can't import (#289)
		found("Severance.S01E02.1080p.WEB-DL-GROUP", 2*gib, 5),
	})
	if !out[0].Approved() || out[0].Pack {
		t.Errorf("got %q %q, want the single episode first", out[0].Release.Title, out[0].Rejections)
	}
	if !out[1].Approved() {
		t.Errorf("the pack is the fallback: %q", out[1].Rejections)
	}
}

func TestDecideEpisodeRejections(t *testing.T) {
	cases := []struct {
		title string
		want  []string
	}{
		{"Severance.S01E02.1080p.WEB-DL-GROUP", nil},
		{"Severance.S01E03.1080p.WEB-DL-GROUP", []string{"Wrong episode"}},
		{"Severance.S02.1080p.WEB-DL-GROUP", []string{"Wrong season"}},
		{"Other.S01E02.1080p.WEB-DL-GROUP", []string{"Unknown Series"}},
	}
	for _, c := range cases {
		got := DecideEpisode(episodeContext(), []Candidate{found(c.title, gib, 5)})[0].Rejections
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.title, got, c.want)
		}
	}
}

func sizes(p models.QualityProfile, low, preferred, high float64) models.QualityProfile {
	for i := range p.Items {
		p.Items[i].MinSize, p.Items[i].PreferredSize, p.Items[i].MaxSize = &low, &preferred, &high
	}
	return p
}

// A season pack is judged against the total runtime of its episodes.
func TestDecideEpisodeSizeLimits(t *testing.T) {
	m := episodeContext()
	m.Episode.Profile = sizes(m.Episode.Profile, 10, 20, 30)
	m.Episode.Runtime = 50
	second := m.Episode
	second.EpisodeNumber = 3
	m.Season = []models.Episode{m.Episode, second}

	const mb = int64(1) << 20
	cases := []struct {
		title    string
		size     int64
		approved bool
	}{
		{"Severance.S01E02.1080p.WEB-DL", 1000 * mb, true},
		{"Severance.S01E02.1080p.WEB-DL", 400 * mb, false},
		{"Severance.S01E02.1080p.WEB-DL", 1600 * mb, false},
		{"Severance.S01.1080p.WEB-DL", 2800 * mb, true},
		{"Severance.S01.1080p.WEB-DL", 3100 * mb, false},
		{"Severance.S01E02.1080p.WEB-DL", 0, true}, // unknown size
	}
	for _, c := range cases {
		d := DecideEpisode(m, []Candidate{found(c.title, c.size, 5)})[0]
		if d.Approved() != c.approved {
			t.Errorf("%s %d: %q", c.title, c.size/mb, d.Rejections)
		}
	}

	m.Episode.Runtime, m.Season = 0, nil
	d := DecideEpisode(m, []Candidate{found("Severance.S01E02.1080p.WEB-DL", 1000*mb, 5)})[0]
	if !slices.Equal(d.Rejections, []string{"Runtime is 0, unable to validate size until it is available"}) {
		t.Errorf("unknown runtime: %q", d.Rejections)
	}
}

// Quality, then seeders, come first; the preferred size only breaks ties.
func TestDecideEpisodePreferredSize(t *testing.T) {
	m := episodeContext()
	m.Episode.Profile = sizes(m.Episode.Profile, 0, 20, 100)
	m.Episode.Runtime = 50
	const mb = int64(1) << 20
	out := DecideEpisode(m, []Candidate{
		found("Severance.S01E02.1080p.WEB-DL-BIG", 4000*mb, 5),
		found("Severance.S01E02.1080p.WEB-DL-NEAR", 1100*mb, 5),
		found("Severance.S01E02.1080p.WEB-DL-SEEDED", 4000*mb, 500),
	})
	got := []string{out[0].ReleaseGroup, out[1].ReleaseGroup, out[2].ReleaseGroup}
	if !slices.Equal(got, []string{"SEEDED", "NEAR", "BIG"}) {
		t.Errorf("order %q", got)
	}
}

func TestDecideEpisodeReleaseAndDelayProfiles(t *testing.T) {
	const title = "Severance.S01E02.1080p.WEB-DL.x264-GROUP"
	released := found(title, gib, 5)
	released.Release.PublishDate = time.Now().Add(-time.Hour)

	m := episodeContext()
	m.Rules = Rules{
		Delay:   models.DelayProfile{EnableTorrent: true, PreferredProtocol: models.IndexerProtocolTorrent, TorrentDelay: 120},
		Release: []models.ReleaseProfile{{Enabled: true, Required: []string{"REPACK"}, Ignored: []string{"/x26[45]/i"}}},
	}
	got := DecideEpisode(m, []Candidate{released})[0].Rejections
	want := []string{"Does not contain one of the required terms: REPACK"}
	if !slices.Equal(got, want) {
		t.Errorf("required: %q", got)
	}
	m.Rules.Release[0].Required = nil
	if got := DecideEpisode(m, []Candidate{released})[0].Rejections; !slices.Equal(got, []string{"Contains these ignored terms: /x26[45]/i"}) {
		t.Errorf("ignored: %q", got)
	}
	m.Rules.Release = nil
	if got := DecideEpisode(m, []Candidate{released})[0].Rejections; !slices.Equal(got, []string{"Waiting for better quality release"}) {
		t.Errorf("delayed: %q", got)
	}
	m.UserInvoked = true
	if d := DecideEpisode(m, []Candidate{released})[0]; !d.Approved() {
		t.Errorf("a search the user asked for is not delayed: %q", d.Rejections)
	}
	m.UserInvoked, m.Rules.Delay.BypassIfHighestQuality = false, true
	best := found("Severance.S01E02.2160p.Remux", gib, 5)
	best.Release.PublishDate = released.Release.PublishDate
	if d := DecideEpisode(m, []Candidate{best})[0]; !d.Approved() {
		t.Errorf("the highest quality skips the delay: %q", d.Rejections)
	}
}
