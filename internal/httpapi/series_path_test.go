package httpapi

import "testing"

// Deleting a series must not take another title or a root folder (#631).
func TestSeriesFolderConflicts(t *testing.T) {
	roots := []string{"/data/series", "/data/series/kids"}
	others := []libraryFolder{{"Other", "/data/series/Other"}, {"Film", "/data/series/Collection/Film (2024)"}}
	for _, test := range []struct {
		dir          string
		delete, give bool // whether it is refused
	}{
		{"/data/series/Show", false, false},
		{"/data/series/Other 2", false, false},
		{"/data/series/Other", true, true},            // shared
		{"/data/series/Collection", true, true},       // holds a movie
		{"/data/series", true, true},                  // a root folder
		{"/data", true, true},                         // holds the root folders
		{"/data/series/Other/Extra", false, true},     // inside another title
		{"/data/series/kids", true, true},             // a nested root folder
		{"/data/series/Show/../Other", true, true},
	} {
		if got := deleteConflict(test.dir, roots, others) != nil; got != test.delete {
			t.Errorf("deleteConflict(%q) refused = %v, want %v", test.dir, got, test.delete)
		}
		if got := pathConflict(test.dir, roots, others) != nil; got != test.give {
			t.Errorf("pathConflict(%q) refused = %v, want %v", test.dir, got, test.give)
		}
	}
}
