package mediamanage

import (
	"os"
	"path/filepath"
	"testing"
)

// The extra files a user lists are still limited to video and subtitles.
func TestImportExtrasNeverImportsOtherTypes(t *testing.T) {
	downloads, library := t.TempDir(), t.TempDir()
	src := filepath.Join(downloads, "Heat.mkv")
	for _, p := range []string{src, filepath.Join(downloads, "Heat.en.srt"), filepath.Join(downloads, "Heat.exe"), filepath.Join(downloads, "Heat.nfo")} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := Settings{ImportExtraFiles: true, ExtraFileExtensions: "srt,exe,nfo"}
	if err := s.ImportExtras(src, filepath.Join(library, "Heat (1995).mkv")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(library)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "Heat (1995).en.srt" {
		t.Errorf("imported %v, want only the subtitle", entries)
	}
}

func TestIsVideo(t *testing.T) {
	for _, name := range []string{"a.MKV", "a.divx", "a.xvid", "a.ogm", "a.ogv", "a.3gp", "a.m2v", "a.wtv", "a.mk3d"} {
		if !IsVideo(name) {
			t.Errorf("IsVideo(%q) = false", name)
		}
	}
	for _, name := range []string{"a.iso", "a.img", "a.vob", "a.exe", "a.m3u", "a.strm", "a.bin", "mkv"} {
		if IsVideo(name) {
			t.Errorf("IsVideo(%q) = true", name)
		}
	}
}
