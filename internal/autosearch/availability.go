// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/Movies/Movie.cs (IsAvailable).
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package autosearch

import "time"

// IsAvailable is Radarr's Movie.IsAvailable for "YYYY-MM-DD" release dates.
func IsAvailable(minimum, inCinemas, digital, physical string, now time.Time) bool {
	return isAvailable(minimum, releaseDates{InCinemas: inCinemas, Digital: digital, Physical: physical}, now)
}

// releaseDates are a movie's TMDB release dates, "" when unknown.
type releaseDates struct {
	InCinemas string
	Digital   string
	Physical  string
}

func parseDate(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	return t, err == nil
}

// isAvailable reports whether a movie has reached its minimum availability:
// "announced" at once, "inCinemas" from its cinema date, "released" from
// the earlier of its digital and physical dates, or 90 days after cinemas
// when neither is known.
func isAvailable(minimum string, d releaseDates, now time.Time) bool {
	if minimum == "announced" {
		return true
	}
	cinema, hasCinema := parseDate(d.InCinemas)
	if minimum == "inCinemas" && hasCinema {
		return !now.Before(cinema)
	}
	digital, hasDigital := parseDate(d.Digital)
	physical, hasPhysical := parseDate(d.Physical)
	switch {
	case hasDigital && hasPhysical:
		if physical.Before(digital) {
			digital = physical
		}
		return !now.Before(digital)
	case hasDigital:
		return !now.Before(digital)
	case hasPhysical:
		return !now.Before(physical)
	case hasCinema:
		return !now.Before(cinema.AddDate(0, 0, 90))
	}
	return false
}
