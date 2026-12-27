package httpapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectMovieFolder(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "Full (2000)")
	empty := filepath.Join(root, "Empty (2000)")
	for _, dir := range []string{full, empty} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(full, "a.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(root, "Gone (2000)")
	unmounted := t.TempDir()

	cases := []struct {
		name     string
		root     string
		folder   string
		recorded bool
		want     diskState
	}{
		{"file present", root, full, true, diskHasFile},
		{"folder without a video", root, empty, true, diskNoFile},
		{"recorded folder deleted", root, gone, true, diskNoFile},
		{"guessed folder absent", root, gone, false, diskUnknown},
		{"empty root folder", unmounted, filepath.Join(unmounted, "Gone (2000)"), true, diskUnknown},
		{"missing root folder", gone, filepath.Join(gone, "x"), true, diskUnknown},
	}
	for _, c := range cases {
		if got, _ := inspectMovieFolder(c.root, c.folder, c.recorded); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
