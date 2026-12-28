package httpapi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

func writeTree(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func treeOf(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, f := range listMovieFiles(dir) {
		out = append(out, f.RelativePath)
	}
	slices.Sort(out)
	return out
}

func TestRenamePreviewsKeepTheVersion(t *testing.T) {
	movie := models.MovieLibraryEntry{ID: 3, Title: "Heat", Year: 1995, Version: 2, FolderPath: "/movies/Heat (1995) (Version 2)"}
	got := renamePreviews(movie, naming.Movie{Title: movie.Title, Year: movie.Year, Version: movie.Version}, []models.MovieFile{
		{ID: 7, RelativePath: "heat.1080p.mkv"},
		{ID: 8, RelativePath: "Heat (1995) (Version 2).mp4"},
	})
	if len(got) != 1 || got[0].MovieFileID != 7 || got[0].ExistingPath != "heat.1080p.mkv" ||
		got[0].NewPath != "Heat (1995) (Version 2).mkv" || got[0].Path != movie.FolderPath {
		t.Fatalf("previews = %+v", got)
	}
}

func TestRenameSidecars(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, "New (2000).mkv", "old.en.srt", "old.nfo", "old.cd2.mkv", "old.cd2.srt", "older.srt")
	renameSidecars(filepath.Join(dir, "old.mkv"), filepath.Join(dir, "New (2000).mkv"))
	want := []string{"New (2000).en.srt", "New (2000).mkv", "New (2000).nfo", "old.cd2.mkv", "old.cd2.srt", "older.srt"}
	if got := treeOf(t, dir); !slices.Equal(got, want) {
		t.Fatalf("files = %v", got)
	}
}

func TestMoviePathProblem(t *testing.T) {
	roots := []string{"/data/movies", "/data/movies/kids"}
	others := []string{"/data/movies/Heat (1995)"}
	for path, want := range map[string]string{
		"relative":                  "Invalid Path",
		"/data/movies":              "already configured as a root folder",
		"/data/movies/Heat (1995)":  "already configured for an existing movie",
		"/data":                     "is an ancestor of an existing movie",
		"/etc/passwd":               "inside a folder from Settings",
		"/data/movies/../../etc":    "inside a folder from Settings",
		"/data/movies/kids/Up":      "",
		"/data/movies/Alien (1979)": "",
	} {
		_, got := moviePathProblem(filepath.Clean(path), roots, others)
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	if root, _ := moviePathProblem("/data/movies/kids/Up", roots, others); root != "/data/movies/kids" {
		t.Errorf("root = %s", root)
	}
}

func TestListMovieFoldersStaysInRoots(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "movies")
	writeTree(t, base, "movies/Heat/a.mkv", "secret/b")
	if err := os.Symlink(filepath.Join(base, "secret"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	roots := []string{root}
	top, err := listMovieFolders(roots, "")
	if err != nil || top.Path != "/" || !slices.Equal(top.Directories, roots) {
		t.Fatalf("top = %+v, %v", top, err)
	}
	in, err := listMovieFolders(roots, root)
	if err != nil || !slices.Equal(in.Directories, []string{"Heat"}) || *in.Parent != "/" {
		t.Fatalf("root = %+v, %v", in, err)
	}
	for _, path := range []string{base, filepath.Join(root, "link"), filepath.Join(root, ".."), "/etc"} {
		if resp, err := listMovieFolders(roots, path); err == nil {
			t.Errorf("%s listed: %+v", path, resp)
		}
	}
}

func TestTransferFolder(t *testing.T) {
	base := t.TempDir()
	from, to := filepath.Join(base, "from"), filepath.Join(base, "to")
	writeTree(t, from, "Heat.mkv", "Extras/trailer.mkv")
	if err := transferFolder(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatal("the old folder is still there")
	}
	if b, err := os.ReadFile(filepath.Join(to, "Extras", "trailer.mkv")); err != nil || string(b) != "Extras/trailer.mkv" {
		t.Fatalf("copy = %q, %v", b, err)
	}
	// An existing destination is never written into or removed.
	writeTree(t, from, "Heat.mkv")
	if err := transferFolder(from, to); err == nil {
		t.Fatal("moved onto an existing folder")
	}
	if len(treeOf(t, to)) != 2 || len(treeOf(t, from)) != 1 {
		t.Fatal("files were lost")
	}
}
