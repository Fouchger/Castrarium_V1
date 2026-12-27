package httpapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseMovieTerm(t *testing.T) {
	cases := map[string]movieLookupTerm{
		"1883 (2021) (tt13991232)": {ImdbID: "tt13991232"},
		"Dune {tmdb-438631}":       {TmdbID: 438631},
		"The Matrix (1999)":        {Title: "The Matrix", Year: 1999},
		"movie.2008.bluray":        {Title: "movie", Year: 2008},
		"Blade Runner 2049 (2017)": {Title: "Blade Runner 2049", Year: 2017},
		"Blade Runner 2049":        {Title: "Blade Runner 2049"},
		"1923":                     {Title: "1923"},
		"9-1-1 - Lone Star":        {Title: "9-1-1 - Lone Star"},
	}
	for term, want := range cases {
		if got := parseMovieTerm(term); got != want {
			t.Errorf("parseMovieTerm(%q) = %+v, want %+v", term, got, want)
		}
	}
}

func TestListUnmappedFoldersAndFindMovieFile(t *testing.T) {
	root := t.TempDir()
	write := func(rel string, size int) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("B Movie/B.1080p.mkv", 10)
	write("B Movie/Sample/sample.mkv", 100)
	write("B Movie/B-trailer.mkv", 100)
	write("a movie/a.mp4", 1)
	write("Mapped/m.mkv", 1)
	write(".hidden/h.mkv", 1)
	write("lost+found/x", 1)

	got, err := listUnmappedFolders(root, map[string]bool{filepath.Join(root, "Mapped"): true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "a movie" || got[1].Name != "B Movie" {
		t.Fatalf("unmapped = %+v", got)
	}
	if file := findMovieFile(filepath.Join(root, "B Movie")); filepath.Base(file) != "B.1080p.mkv" {
		t.Errorf("findMovieFile = %q", file)
	}
}
