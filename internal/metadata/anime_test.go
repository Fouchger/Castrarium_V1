package metadata

import "testing"

func TestIsAnime(t *testing.T) {
	tests := []struct {
		name     string
		keywords []Genre
		want     bool
	}{
		{"no keywords", nil, false},
		{"unrelated keywords only", []Genre{{ID: 1, Name: "based on novel"}, {ID: 2, Name: "robot"}}, false},
		{"anime keyword present", []Genre{{ID: 1, Name: "based on novel"}, {ID: AnimeKeywordID, Name: "anime"}}, true},
		{"anime keyword only", []Genre{{ID: AnimeKeywordID, Name: "anime"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsAnime(tt.keywords); got != tt.want {
				t.Errorf("IsAnime(%v) = %v, want %v", tt.keywords, got, tt.want)
			}
		})
	}
}
