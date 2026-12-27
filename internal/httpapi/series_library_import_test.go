package httpapi

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseSeriesTerm(t *testing.T) {
	cases := map[string]seriesLookupTerm{
		"28 Days Later (2002) (tt0289043)": {Source: "imdb_id", ExternID: "tt0289043"},
		"Some Show {tvdb-1234}":            {Source: "tvdb_id", ExternID: "1234"},
		"Some Show [tmdbid=99]":            {Source: "tmdb", ExternID: "99"},
		"Breaking.Bad (2008)":              {Title: "Breaking Bad", Year: 2008},
		"1923":                             {Title: "1923"},
	}
	for term, want := range cases {
		if got := parseSeriesTerm(term); got != want {
			t.Errorf("parseSeriesTerm(%q) = %+v, want %+v", term, got, want)
		}
	}
}

func TestEpisodeNumbers(t *testing.T) {
	cases := map[string][]int{
		"Show.S01E02.1080p.mkv":   {2},
		"Show - S01E02E03.mkv":    {2, 3},
		"Show - s01e02-e03.mkv":   {2, 3},
		"Show.2024.01.02.mkv":     nil,
		"Show - Season 1 - 2.mkv": nil,
	}
	for name, want := range cases {
		if _, got, _ := episodeNumbers(name); !reflect.DeepEqual(got, want) {
			t.Errorf("episodeNumbers(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestSeriesFolderListing(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{
		"b Show/Season 01/b.S01E01.mkv",
		"b Show/Extras/b.S01E02.mkv",
		"b Show/.hidden/b.S01E03.mkv",
		"A Show/a.S01E01.mkv",
		"Mapped/m.S01E01.mkv",
		"@eaDir/x.mkv",
	} {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	folders, err := listUnmappedSeriesFolders(root, map[string]bool{filepath.Join(root, "Mapped"): true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range folders {
		names = append(names, f.Name)
	}
	if want := []string{"A Show", "b Show"}; !reflect.DeepEqual(names, want) {
		t.Errorf("unmapped = %v, want %v", names, want)
	}
	files, err := seriesVideoFiles(filepath.Join(root, "b Show"))
	if err != nil || len(files) != 1 {
		t.Errorf("seriesVideoFiles = %v, %v, want only the season file", files, err)
	}
}
