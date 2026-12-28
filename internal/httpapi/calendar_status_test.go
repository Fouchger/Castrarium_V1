package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestCalendarStatus(t *testing.T) {
	for _, c := range []struct {
		hasFile, downloading, due bool
		want                      string
	}{
		{true, false, true, calendarDownloaded},
		{true, false, false, calendarDownloaded},
		{false, false, true, calendarMissing},
		{false, false, false, ""},
		{false, true, false, calendarDownloading},
		{true, true, true, calendarDownloading},
	} {
		if got := calendarStatus(c.hasFile, c.downloading, c.due); got != c.want {
			t.Errorf("calendarStatus(%v, %v, %v) = %q, want %q", c.hasFile, c.downloading, c.due, got, c.want)
		}
	}
}

func TestActiveDownloadsEpisodes(t *testing.T) {
	ep := func(id, season, number int) models.Episode {
		return models.Episode{ID: id, SeriesID: 1, SeasonNumber: season, EpisodeNumber: number}
	}

	single := newActiveDownloads()
	single.addEpisodeGrab(ep(10, 1, 1), "Show.S01E01.1080p")
	if !single.hasEpisode(ep(10, 1, 1)) || single.hasEpisode(ep(11, 1, 2)) {
		t.Error("a single episode release covers only that episode")
	}

	double := newActiveDownloads()
	double.addEpisodeGrab(ep(10, 1, 1), "Show.S01E01E02.1080p")
	if !double.hasEpisode(ep(11, 1, 2)) || double.hasEpisode(ep(12, 1, 3)) {
		t.Error("a double episode release covers both episodes")
	}

	pack := newActiveDownloads()
	pack.addEpisodeGrab(ep(10, 1, 1), "Show.S01.1080p")
	if !pack.hasEpisode(ep(11, 1, 2)) || pack.hasEpisode(ep(20, 2, 1)) {
		t.Error("a season pack covers its season")
	}
}
