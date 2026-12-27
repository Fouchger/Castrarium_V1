package autosearch

import (
	"testing"
	"time"
)

func TestIsAvailable(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		minimum string
		dates   releaseDates
		want    bool
	}{
		{"announced needs no date", "announced", releaseDates{}, true},
		{"in cinemas", "inCinemas", releaseDates{InCinemas: "2026-05-01"}, true},
		{"not yet in cinemas", "inCinemas", releaseDates{InCinemas: "2026-07-01"}, false},
		{"released waits for disc or web", "released", releaseDates{InCinemas: "2026-05-01", Digital: "2026-07-01"}, false},
		{"earlier of digital and physical", "released", releaseDates{Digital: "2026-07-01", Physical: "2026-05-01T00:00:00.000Z"}, true},
		{"90 days after cinemas", "released", releaseDates{InCinemas: "2026-01-01"}, true},
		{"within 90 days", "released", releaseDates{InCinemas: "2026-05-01"}, false},
		{"no dates", "released", releaseDates{}, false},
	}
	for _, c := range cases {
		if got := isAvailable(c.minimum, c.dates, now); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
