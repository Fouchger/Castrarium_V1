package category

import "testing"

func TestIDByName(t *testing.T) {
	cases := map[string]int{
		"Movies":    2000,
		"Movies/HD": 2040,
		"TV/Anime":  5070,
		"Audio/MP3": 3010,
	}
	for name, want := range cases {
		got, ok := IDByName(name)
		if !ok {
			t.Errorf("IDByName(%q): not found", name)
			continue
		}
		if got != want {
			t.Errorf("IDByName(%q) = %d, want %d", name, got, want)
		}
	}
	if _, ok := IDByName("Not A Real Category"); ok {
		t.Error("IDByName(garbage): want not found, got a match")
	}
}
