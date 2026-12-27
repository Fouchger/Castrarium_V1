package autosearch

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
)

func TestEpisodeMatches(t *testing.T) {
	cases := []struct {
		name                     string
		season, episode          int
		releaseTitle             string
		wantMatched, wantIsPack  bool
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

func TestSelectBestEpisodeRelease_PrefersSingleEpisodeOverLargerPack(t *testing.T) {
	episode := models.Episode{SeriesTitle: "Severance", SeasonNumber: 1, EpisodeNumber: 2, QualityCutoff: "Unknown"}

	candidates := []candidate{
		rel("Severance.S01E02.1080p.WEB-DL-GROUP", 2_000_000_000),
		rel("Severance.S01.COMPLETE.1080p.WEB-DL-GROUP", 20_000_000_000), // larger, but can't import (#289)
	}

	best, ok := selectBestEpisodeRelease(episode, candidates)
	if !ok {
		t.Fatal("expected a match, got none")
	}
	if best.release.Title != "Severance.S01E02.1080p.WEB-DL-GROUP" {
		t.Errorf("got %q, want the single-episode release despite its smaller size", best.release.Title)
	}
}

func TestSelectBestEpisodeRelease_FallsBackToPackWhenNoSingleEpisode(t *testing.T) {
	episode := models.Episode{SeriesTitle: "Severance", SeasonNumber: 1, EpisodeNumber: 2, QualityCutoff: "Unknown"}

	candidates := []candidate{
		rel("Severance.S01.COMPLETE.1080p.WEB-DL-GROUP", 20_000_000_000),
	}

	best, ok := selectBestEpisodeRelease(episode, candidates)
	if !ok {
		t.Fatal("expected a fallback match to the pack, got none")
	}
	if best.release.Title != "Severance.S01.COMPLETE.1080p.WEB-DL-GROUP" {
		t.Errorf("got %q, want the season pack (the only candidate)", best.release.Title)
	}
}

func rel(title string, size int64) candidate {
	return candidate{release: indexers.Release{Title: title, Size: size}, indexerName: "TestIndexer"}
}
