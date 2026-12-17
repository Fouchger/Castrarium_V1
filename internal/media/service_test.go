package media

import "testing"

func TestReleaseYear(t *testing.T) {
	cases := []struct {
		dateStr string
		want    int
	}{
		{"1999-03-31", 1999},
		{"2020-05-01", 2020},
		{"", 0},
		{"not-a-date", 0},
		{"abc", 0},
	}
	for _, c := range cases {
		if got := releaseYear(c.dateStr); got != c.want {
			t.Errorf("releaseYear(%q) = %d, want %d", c.dateStr, got, c.want)
		}
	}
}
