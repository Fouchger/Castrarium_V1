package cardigann

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"testing"
)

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

// ---- #350 item 2: multi-path fan-out ----

func pathNames(paths []SearchPath) []string {
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = p.Path
	}
	sort.Strings(names)
	return names
}

// A query whose requested categories span both a TV- and a Movies-scoped
// path matches both -- the new behavior #350 adds. selectSearchPath (the
// single-path wrapper every pre-#350 call site still uses) keeps picking
// just the first of them, so it's unaffected by a case it never needs to
// handle: nothing before #350 ever requested categories spanning two of a
// definition's own paths at once.
func TestSelectSearchPathsFansOutAcrossMatchingPaths(t *testing.T) {
	tv := SearchPath{Path: "tv.php", Categories: []string{"1"}}
	movies := SearchPath{Path: "movies.php", Categories: []string{"2"}}
	def := multiPathDef(tv, movies)

	got := selectSearchPaths(def, []int{5000, 2000})
	if names := pathNames(got); len(names) != 2 || names[0] != "movies.php" || names[1] != "tv.php" {
		t.Errorf("selectSearchPaths(mixed categories) = %v, want [movies.php tv.php]", names)
	}
}

// A single-match query (the overwhelming majority, and every case the
// existing selectSearchPath tests already cover) still returns exactly
// one path, matching selectSearchPath exactly.
func TestSelectSearchPathsSingleMatchUnaffected(t *testing.T) {
	tv := SearchPath{Path: "tv.php", Categories: []string{"1"}}
	movies := SearchPath{Path: "movies.php", Categories: []string{"2"}}
	def := multiPathDef(tv, movies)

	for _, cats := range [][]int{{5000}, {2000}, nil, {7000}} {
		got := selectSearchPaths(def, cats)
		single := selectSearchPath(def, cats)
		if len(got) != 1 || got[0].Path != single.Path {
			t.Errorf("selectSearchPaths(%v) = %v, want exactly [%s] (selectSearchPath's own pick)", cats, pathNames(got), single.Path)
		}
	}
}

// Search fans a mixed-category query out across every matching path and
// merges the results, deduplicating by Details -- the end-to-end version
// of TestSelectSearchPathsFansOutAcrossMatchingPaths.
func TestSearchFansOutAndMergesAcrossPaths(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tv.php":
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="title">A Show S01E01</td><td class="dl"><a href="/d/tv1">dl</a></td></tr>
			</table></body></html>`))
		case "/movies.php":
			_, _ = w.Write([]byte(`<html><body><table>
				<tr><td class="title">A Movie 2020</td><td class="dl"><a href="/d/movie1">dl</a></td></tr>
				<tr><td class="title">A Show S01E01</td><td class="dl"><a href="/d/tv1">dl</a></td></tr>
			</table></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	def := &Definition{
		ID:    "multi",
		Links: []string{server.URL},
		Caps: Caps{
			CategoryMappings: []CategoryMapping{
				{ID: "1", Cat: "TV"},
				{ID: "2", Cat: "Movies"},
			},
		},
		Search: SearchBlock{
			Paths: []SearchPath{
				{Path: "tv.php", Categories: []string{"1"}},
				{Path: "movies.php", Categories: []string{"2"}},
			},
			Rows: RowsBlock{Selector: "tr"},
			Fields: map[string]Field{
				"title":   {Selector: "td.title"},
				"details": {Selector: "td.dl a", Attribute: "href"},
			},
		},
	}

	results, err := Search(context.Background(), def, Query{Keywords: "a", Categories: []int{5000, 2000}}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Search returned %d results, want 2 (deduplicated): %+v", len(results), results)
	}
	titles := map[string]bool{}
	for _, r := range results {
		titles[r.Title] = true
	}
	if !titles["A Show S01E01"] || !titles["A Movie 2020"] {
		t.Errorf("Search results = %+v, want one of each title", results)
	}
}

// One path failing (its endpoint down) doesn't fail the whole fan-out as
// long as at least one other matching path succeeds.
func TestSearchFanOutToleratesOnePathFailing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tv.php" {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`<html><body><table><tr><td class="title">A Movie</td></tr></table></body></html>`))
	}))
	defer server.Close()

	def := &Definition{
		ID:    "multi",
		Links: []string{server.URL},
		Caps: Caps{
			CategoryMappings: []CategoryMapping{
				{ID: "1", Cat: "TV"},
				{ID: "2", Cat: "Movies"},
			},
		},
		Search: SearchBlock{
			Paths: []SearchPath{
				{Path: "tv.php", Categories: []string{"1"}},
				{Path: "movies.php", Categories: []string{"2"}},
			},
			Rows:   RowsBlock{Selector: "tr"},
			Fields: map[string]Field{"title": {Selector: "td.title"}},
		},
	}

	results, err := Search(context.Background(), def, Query{Keywords: "a", Categories: []int{5000, 2000}}, nil, server.Client())
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 || results[0].Title != "A Movie" {
		t.Errorf("Search results = %+v, want just [A Movie]", results)
	}
}

// ---- #350 item 3: per-path inputs/inheritinputs overrides ----

func TestEffectiveSearchInputsMergesOnTopByDefault(t *testing.T) {
	def := &Definition{
		Search: SearchBlock{Inputs: map[string]string{"a": "1", "b": "2"}},
	}
	path := SearchPath{Inputs: map[string]string{"b": "override", "c": "3"}}
	got := effectiveSearchInputs(def, path)
	want := map[string]string{"a": "1", "b": "override", "c": "3"}
	if len(got) != len(want) {
		t.Fatalf("effectiveSearchInputs = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("effectiveSearchInputs[%s] = %q, want %q", k, got[k], v)
		}
	}
}

func TestEffectiveSearchInputsNoPathInputsUsesSearchLevelOnly(t *testing.T) {
	def := &Definition{Search: SearchBlock{Inputs: map[string]string{"a": "1"}}}
	got := effectiveSearchInputs(def, SearchPath{})
	if len(got) != 1 || got["a"] != "1" {
		t.Errorf("effectiveSearchInputs(no path inputs) = %v, want {a: 1}", got)
	}
}

func TestEffectiveSearchInputsFalseInheritUsesPathOnly(t *testing.T) {
	no := false
	def := &Definition{Search: SearchBlock{Inputs: map[string]string{"a": "1"}}}
	path := SearchPath{Inputs: map[string]string{"b": "2"}, InheritInputs: &no}
	got := effectiveSearchInputs(def, path)
	if len(got) != 1 || got["b"] != "2" {
		t.Errorf("effectiveSearchInputs(inheritinputs=false) = %v, want {b: 2} only", got)
	}
}

func TestBuildSearchURLAppliesPathOwnInputs(t *testing.T) {
	def := &Definition{
		ID:    "test",
		Links: []string{"https://example.com"},
		Search: SearchBlock{
			Paths: []SearchPath{{
				Path:   "search.php",
				Inputs: map[string]string{"scene": "0"},
			}},
			Inputs: map[string]string{"keywords": "{{ .Keywords }}"},
		},
	}
	got, err := BuildSearchURL(def, Query{Keywords: "x"}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	if parsed.Query().Get("keywords") != "x" {
		t.Errorf("keywords = %q, want x (search-level input, inherited by default)", parsed.Query().Get("keywords"))
	}
	if parsed.Query().Get("scene") != "0" {
		t.Errorf("scene = %q, want 0 (path's own input)", parsed.Query().Get("scene"))
	}
}

func TestBuildSearchURLInheritInputsFalseDropsSearchLevelInputs(t *testing.T) {
	no := false
	def := &Definition{
		ID:    "test",
		Links: []string{"https://example.com"},
		Search: SearchBlock{
			Paths: []SearchPath{{
				Path:          "search.php",
				Inputs:        map[string]string{"scene": "0"},
				InheritInputs: &no,
			}},
			Inputs: map[string]string{"keywords": "{{ .Keywords }}"},
		},
	}
	got, err := BuildSearchURL(def, Query{Keywords: "x"}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	if parsed.Query().Has("keywords") {
		t.Errorf("keywords present (%q), want dropped: inheritinputs is false", parsed.Query().Get("keywords"))
	}
	if parsed.Query().Get("scene") != "0" {
		t.Errorf("scene = %q, want 0", parsed.Query().Get("scene"))
	}
}

// ---- #350 item 1: per-mode query params reach a search.inputs template ----

func TestBuildSearchURLExposesPerModeParamsToInputsTemplate(t *testing.T) {
	def := &Definition{
		ID:    "test",
		Links: []string{"https://example.com"},
		Search: SearchBlock{
			Paths: []SearchPath{{Path: "search.php"}},
			Inputs: map[string]string{
				"season": "{{ .Season }}",
				"ep":     "{{ .Ep }}",
				"imdb":   "{{ .IMDBID }}",
				"tvdb":   "{{ .TVDBID }}",
			},
		},
	}
	q := Query{Keywords: "x"}
	q.Mode, q.Season, q.Ep, q.IMDBID, q.TVDBID = "tvsearch", "3", "7", "tt0133093", "12345"
	got, err := BuildSearchURL(def, q, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	for name, want := range map[string]string{"season": "3", "ep": "7", "imdb": "tt0133093", "tvdb": "12345"} {
		if g := parsed.Query().Get(name); g != want {
			t.Errorf("%s = %q, want %q (full query: %q)", name, g, want, parsed.RawQuery)
		}
	}
}
