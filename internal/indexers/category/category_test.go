package category

import "testing"

func TestName(t *testing.T) {
	cases := map[int]string{
		Movies: "Movies",
		2040:   "Movies",
		TV:     "TV",
		5080:   "TV",
		9999:   "",
	}
	for id, want := range cases {
		if got := Name(id); got != want {
			t.Errorf("Name(%d) = %q, want %q", id, got, want)
		}
	}
}
