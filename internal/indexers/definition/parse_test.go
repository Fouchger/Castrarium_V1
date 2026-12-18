package definition

import (
	"testing"
	"time"
)

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"1.5 GB":  int64(1.5 * (1 << 30)),
		"750 MiB": 750 * (1 << 20),
		"2GB":     2 * (1 << 30),
		"garbage": 0,
		"":        0,
	}
	for raw, want := range cases {
		if got := parseSize(raw); got != want {
			t.Errorf("parseSize(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestParseInt(t *testing.T) {
	cases := map[string]int{
		"42":         42,
		"12 seeders": 12,
		"":           0,
		"none":       0,
	}
	for raw, want := range cases {
		if got := parseInt(raw); got != want {
			t.Errorf("parseInt(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestParseDate(t *testing.T) {
	got := parseDate("2024-01-15")
	want := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("parseDate(%q) = %v, want %v", "2024-01-15", got, want)
	}

	if !parseDate("not a date").IsZero() {
		t.Error("parseDate on garbage: want zero time")
	}

	if got := parseDate("2024-01-15T10:30:00Z"); !got.Equal(time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)) {
		t.Errorf("parseDate(RFC3339) = %v, want 2024-01-15T10:30:00Z", got)
	}

	if got := parseDate("1705315800"); got.Unix() != 1705315800 {
		t.Errorf("parseDate(unix seconds) = %v, want unix time 1705315800", got)
	}
	if got := parseDate("1705315800000"); got.UnixMilli() != 1705315800000 {
		t.Errorf("parseDate(unix millis) = %v, want unix millis 1705315800000", got)
	}

	if got := parseDate("now"); time.Since(got) > time.Minute {
		t.Errorf("parseDate(\"now\") = %v, not close to actual now", got)
	}
}

func TestMapCategory(t *testing.T) {
	mappings := []CategoryMapping{
		{SiteCategoryID: "movies", TorznabCatID: 2000},
		{SiteCategoryID: "tv", TorznabCatID: 5000},
	}
	if got := mapCategory("movies", mappings); len(got) != 1 || got[0] != 2000 {
		t.Errorf("mapCategory(movies) = %v, want [2000]", got)
	}
	if got := mapCategory("unknown", mappings); len(got) != 0 {
		t.Errorf("mapCategory(unknown) = %v, want empty", got)
	}
}

func TestResolveURL(t *testing.T) {
	cases := []struct {
		base, raw, want string
	}{
		{"http://example.invalid", "/download/1.torrent", "http://example.invalid/download/1.torrent"},
		{"http://example.invalid", "http://other.invalid/x", "http://other.invalid/x"},
		{"http://example.invalid", "", ""},
	}
	for _, c := range cases {
		if got := resolveURL(c.base, c.raw); got != c.want {
			t.Errorf("resolveURL(%q, %q) = %q, want %q", c.base, c.raw, got, c.want)
		}
	}
}
