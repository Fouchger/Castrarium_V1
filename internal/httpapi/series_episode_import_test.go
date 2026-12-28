package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

// A file is replaced only when its replacement holds all of its episodes
// (#626).
func TestCoversReplacedFiles(t *testing.T) {
	double := "/data/series/Show/Show S01E01E02.mkv"
	e1 := models.SeriesEpisode{ID: 1, EpisodeNumber: 1, Path: double}
	e2 := models.SeriesEpisode{ID: 2, EpisodeNumber: 2, Path: double}
	e3 := models.SeriesEpisode{ID: 3, EpisodeNumber: 3, Path: "/data/series/Show/Show S01E03.mkv"}
	e4 := models.SeriesEpisode{ID: 4, EpisodeNumber: 4}
	e5 := models.SeriesEpisode{ID: 5, EpisodeNumber: 5}
	all := []models.SeriesEpisode{e1, e2, e3, e4, e5}
	for _, test := range []struct {
		name string
		held []models.SeriesEpisode
		want bool
	}{
		{"one half of a double episode", []models.SeriesEpisode{e1}, false},
		{"one half and another episode", []models.SeriesEpisode{e2, e3}, false},
		{"both halves", []models.SeriesEpisode{e1, e2}, true},
		{"a file of its own", []models.SeriesEpisode{e3}, true},
		{"an episode without a file", []models.SeriesEpisode{e4}, true},
	} {
		if got := coversReplacedFiles(all, test.held); got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}
