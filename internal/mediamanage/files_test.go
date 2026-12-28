package mediamanage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestRecycleBin(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	s := Settings{RecycleBin: bin, RecycleBinCleanupDays: 7}
	file := filepath.Join(root, "Heat", "Heat.mkv")
	write(t, file)
	if err := s.Delete(file); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(bin, "Heat", "Heat.mkv")
	if exists(file) || !exists(kept) {
		t.Fatal("not recycled")
	}
	if err := s.CleanRecycleBin([]string{root}, time.Now()); err != nil || !exists(kept) {
		t.Fatal("emptied too soon", err)
	}
	if err := s.CleanRecycleBin([]string{root}, time.Now().AddDate(0, 0, 8)); err != nil || exists(filepath.Dir(kept)) || !exists(bin) {
		t.Fatal("not emptied", err)
	}
	// A bin that holds the library is never emptied.
	write(t, file)
	s.RecycleBin = filepath.Dir(root)
	if err := s.CleanRecycleBin([]string{root}, time.Now().AddDate(1, 0, 0)); err == nil || !exists(file) {
		t.Fatal("emptied a root folder")
	}
}

func TestExtrasAndEmptyFolders(t *testing.T) {
	downloads, library := t.TempDir(), t.TempDir()
	src := filepath.Join(downloads, "Heat.1995.mkv")
	for _, p := range []string{src, filepath.Join(downloads, "Heat.1995.en.srt"), filepath.Join(downloads, "Heat.1995.nfo")} {
		write(t, p)
	}
	s := Default()
	s.ImportExtraFiles, s.DeleteEmptyFolders = true, true
	dest := filepath.Join(library, "Heat (1995).mkv")
	if err := s.ImportExtras(src, dest); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(library, "Heat (1995).en.srt")) || exists(filepath.Join(library, "Heat (1995).nfo")) {
		t.Fatal("wrong extras")
	}
	empty := filepath.Join(library, "Show", "Season 01")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	s.RemoveEmptyFolders(filepath.Join(library, "Show"), true)
	if exists(empty) || !exists(filepath.Join(library, "Show")) {
		t.Fatal("empty folders")
	}
}

func TestRejectedAndValidate(t *testing.T) {
	s := Default()
	s.UserRejectedExtensions = "exe, .iso"
	if s.Rejected([]string{"a.mkv", "b.ISO"}) != "b.ISO" {
		t.Fatal("not rejected")
	}
	if errs := s.Validate([]string{"/data/movies"}); len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, bin := range []string{"/", "/data", "/data/movies/bin", "relative"} {
		s.RecycleBin = bin
		if s.Validate([]string{"/data/movies"})["recycleBin"] == "" {
			t.Errorf("allowed %s", bin)
		}
	}
}
