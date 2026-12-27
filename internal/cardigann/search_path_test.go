package cardigann

import "testing"

// multiPathDef builds a definition with the standard TV/Movies/XXX tracker
// category mappings used across these tests, plus whatever search paths
// the test itself appends.
func multiPathDef(paths ...SearchPath) *Definition {
	return &Definition{
		ID:    "multi",
		Links: []string{"https://x.test/"},
		Caps: Caps{
			CategoryMappings: []CategoryMapping{
				{ID: "1", Cat: "TV"},
				{ID: "2", Cat: "Movies"},
				{ID: "901", Cat: "XXX"},
			},
		},
		Search: SearchBlock{Paths: paths},
	}
}

func TestSelectSearchPathCatchAllWhenNoCategoriesRequested(t *testing.T) {
	catchAll := SearchPath{Path: "catchall.php"}
	tv := SearchPath{Path: "tv.php", Categories: []string{"1"}}
	def := multiPathDef(catchAll, tv)

	got := selectSearchPath(def, nil)
	if got.Path != catchAll.Path {
		t.Errorf("selectSearchPath with no categories = %q, want the catch-all %q", got.Path, catchAll.Path)
	}
}

func TestSelectSearchPathMatchesRequestedCategory(t *testing.T) {
	tv := SearchPath{Path: "tv.php", Categories: []string{"1"}}
	movies := SearchPath{Path: "movies.php", Categories: []string{"2"}}
	def := multiPathDef(tv, movies)

	if got := selectSearchPath(def, []int{5000}); got.Path != tv.Path {
		t.Errorf("TV category selected %q, want %q", got.Path, tv.Path)
	}
	if got := selectSearchPath(def, []int{2000}); got.Path != movies.Path {
		t.Errorf("Movies category selected %q, want %q", got.Path, movies.Path)
	}
	// A child category (2040, Movies/HD) should still match the parent-level
	// path, same as indexers.MatchesCategories treats any other parent/child
	// pair.
	if got := selectSearchPath(def, []int{2040}); got.Path != movies.Path {
		t.Errorf("Movies/HD child category selected %q, want %q", got.Path, movies.Path)
	}
}

func TestSelectSearchPathNegatedCategoriesExcludePath(t *testing.T) {
	// Mirrors Cardigann's own convention (opensharing-style trackers that
	// mix mainstream and adult content): a general path used for anything
	// but a pure XXX search, and an XXX-only path for when that's all
	// that's requested.
	general := SearchPath{Path: "general.php", Categories: []string{"!", "901"}}
	xxx := SearchPath{Path: "xxx.php", Categories: []string{"901"}}
	def := multiPathDef(general, xxx)

	if got := selectSearchPath(def, []int{5000}); got.Path != general.Path {
		t.Errorf("TV search selected %q, want the negated general path %q", got.Path, general.Path)
	}
	if got := selectSearchPath(def, []int{6000}); got.Path != xxx.Path {
		t.Errorf("XXX search selected %q, want %q", got.Path, xxx.Path)
	}
}

func TestSelectSearchPathFallsBackToFirstPathWithNoMatchOrCatchAll(t *testing.T) {
	tv := SearchPath{Path: "tv.php", Categories: []string{"1"}}
	movies := SearchPath{Path: "movies.php", Categories: []string{"2"}}
	def := multiPathDef(tv, movies)

	// Neither path's categories intersect a Books (7000) search, and there's
	// no catch-all path -- falls back to the first path declared, same as
	// every single-path definition in the catalog behaves today.
	if got := selectSearchPath(def, []int{7000}); got.Path != tv.Path {
		t.Errorf("unmatched category selected %q, want fallback %q", got.Path, tv.Path)
	}
}

func TestSelectSearchPathSingleUnscopedPathIsAlwaysUsed(t *testing.T) {
	// Every definition in the catalog as of #350: one path, no categories.
	only := SearchPath{Path: "search.php"}
	def := multiPathDef(only)

	for _, cats := range [][]int{nil, {5000}, {2040}} {
		if got := selectSearchPath(def, cats); got.Path != only.Path {
			t.Errorf("selectSearchPath(%v) = %q, want %q", cats, got.Path, only.Path)
		}
	}
}

func TestBuildSearchURLSelectsPathByCategory(t *testing.T) {
	tv := SearchPath{Path: "tv?q={{ .Keywords }}", Categories: []string{"1"}}
	movies := SearchPath{Path: "movies?q={{ .Keywords }}", Categories: []string{"2"}}
	def := multiPathDef(tv, movies)

	got, err := BuildSearchURL(def, Query{Keywords: "x", Categories: []int{5000}}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	if want := "https://x.test/tv?q=x"; got != want {
		t.Errorf("BuildSearchURL for a TV category = %q, want %q", got, want)
	}

	got, err = BuildSearchURL(def, Query{Keywords: "x", Categories: []int{2000}}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	if want := "https://x.test/movies?q=x"; got != want {
		t.Errorf("BuildSearchURL for a Movies category = %q, want %q", got, want)
	}
}

func TestTrackerCategoryStandardID(t *testing.T) {
	def := multiPathDef()
	if got := trackerCategoryStandardID(def, "1"); got != 5000 {
		t.Errorf("trackerCategoryStandardID(1) = %d, want 5000", got)
	}
	if got := trackerCategoryStandardID(def, "unknown"); got != 0 {
		t.Errorf("trackerCategoryStandardID(unknown) = %d, want 0", got)
	}
}

func TestSearchPathCategoryIDsNegation(t *testing.T) {
	def := multiPathDef()
	ids, negate := searchPathCategoryIDs(def, SearchPath{Categories: []string{"!", "901"}})
	if !negate || len(ids) != 1 || ids[0] != 6000 {
		t.Errorf("searchPathCategoryIDs(negated) = %v, %v; want [6000], true", ids, negate)
	}
	ids, negate = searchPathCategoryIDs(def, SearchPath{Categories: []string{"2"}})
	if negate || len(ids) != 1 || ids[0] != 2000 {
		t.Errorf("searchPathCategoryIDs = %v, %v; want [2000], false", ids, negate)
	}
	ids, negate = searchPathCategoryIDs(def, SearchPath{})
	if negate || len(ids) != 0 {
		t.Errorf("searchPathCategoryIDs(no categories) = %v, %v; want nil, false", ids, negate)
	}
}
