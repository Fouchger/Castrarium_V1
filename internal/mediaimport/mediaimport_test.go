package mediaimport

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/naming"
)

func writeSourceFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing source file: %v", err)
	}
	return path
}

func TestMovie(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "Some.Movie.2024.1080p.mkv", "movie bytes")

	dest, err := Movie(src, root, "Some: Movie?", 2024)
	if err != nil {
		t.Fatalf("Movie: %v", err)
	}
	want := filepath.Join(root, "Some Movie (2024)", "Some Movie (2024).mkv")
	if dest != want {
		t.Errorf("dest = %q, want %q", dest, want)
	}
	assertSameContent(t, src, dest)
	assertHardlinked(t, src, dest)
}

func TestMovieIsIdempotent(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "movie.mkv", "first import")

	dest1, err := Movie(src, root, "Repeat", 2024)
	if err != nil {
		t.Fatalf("first Movie: %v", err)
	}

	// A second import of the same release (e.g. the job re-running after a
	// transient failure) must not error or duplicate -- it replaces the
	// existing destination file.
	dest2, err := Movie(src, root, "Repeat", 2024)
	if err != nil {
		t.Fatalf("second Movie: %v", err)
	}
	if dest1 != dest2 {
		t.Errorf("destination changed between imports: %q vs %q", dest1, dest2)
	}
	assertSameContent(t, src, dest2)
}

func TestMovieUpgradeWithDifferentExtensionRemovesOldFile(t *testing.T) {
	root := t.TempDir()
	srcDir := t.TempDir()

	oldSrc := writeSourceFile(t, srcDir, "old.mkv", "original quality")
	if _, err := Movie(oldSrc, root, "Upgrade Me", 2024); err != nil {
		t.Fatalf("first import: %v", err)
	}
	oldDest := filepath.Join(root, "Upgrade Me (2024)", "Upgrade Me (2024).mkv")
	if _, err := os.Stat(oldDest); err != nil {
		t.Fatalf("expected the first import's file to exist: %v", err)
	}

	newSrc := writeSourceFile(t, srcDir, "new.mp4", "upgraded quality")
	newDest, err := Movie(newSrc, root, "Upgrade Me", 2024)
	if err != nil {
		t.Fatalf("upgrade import: %v", err)
	}

	if _, err := os.Stat(oldDest); !os.IsNotExist(err) {
		t.Errorf("expected the old .mkv file to be removed after the upgrade, stat err = %v", err)
	}
	assertSameContent(t, newSrc, newDest)
}

func TestEpisodeUpgradeWithDifferentExtensionRemovesOldFile(t *testing.T) {
	root := t.TempDir()
	srcDir := t.TempDir()

	oldSrc := writeSourceFile(t, srcDir, "old.mkv", "original quality")
	if _, err := Episode(oldSrc, root, "Upgrade Show", 2023, 1, 2); err != nil {
		t.Fatalf("first import: %v", err)
	}
	oldDest := filepath.Join(root, "Upgrade Show (2023)", "Season 01", "Upgrade Show (2023) - S01E02.mkv")
	if _, err := os.Stat(oldDest); err != nil {
		t.Fatalf("expected the first import's file to exist: %v", err)
	}

	newSrc := writeSourceFile(t, srcDir, "new.mp4", "upgraded quality")
	newDest, err := Episode(newSrc, root, "Upgrade Show", 2023, 1, 2)
	if err != nil {
		t.Fatalf("upgrade import: %v", err)
	}

	if _, err := os.Stat(oldDest); !os.IsNotExist(err) {
		t.Errorf("expected the old .mkv file to be removed after the upgrade, stat err = %v", err)
	}
	assertSameContent(t, newSrc, newDest)
}

func TestEpisode(t *testing.T) {
	root := t.TempDir()
	src := writeSourceFile(t, t.TempDir(), "Show.S01E02.1080p.mkv", "episode bytes")

	dest, err := Episode(src, root, "Some Show", 2023, 1, 2)
	if err != nil {
		t.Fatalf("Episode: %v", err)
	}
	want := filepath.Join(root, "Some Show (2023)", "Season 01", "Some Show (2023) - S01E02.mkv")
	if dest != want {
		t.Errorf("dest = %q, want %q", dest, want)
	}
	assertSameContent(t, src, dest)
	assertHardlinked(t, src, dest)
}

func TestMultiFileTorrentRejected(t *testing.T) {
	srcDir := t.TempDir()
	root := t.TempDir()

	if _, err := Movie(srcDir, root, "Season Pack", 2024); err != ErrMultiFileTorrent {
		t.Errorf("Movie(directory) error = %v, want ErrMultiFileTorrent", err)
	}
	if _, err := Episode(srcDir, root, "Season Pack", 2024, 1, 1); err != ErrMultiFileTorrent {
		t.Errorf("Episode(directory) error = %v, want ErrMultiFileTorrent", err)
	}
}

func TestMovieMissingSource(t *testing.T) {
	root := t.TempDir()
	if _, err := Movie(filepath.Join(root, "does-not-exist.mkv"), root, "Missing", 2024); err == nil {
		t.Error("expected an error for a missing source file, got nil")
	}
}

// importers runs a test against both Movie and Episode: dir is the folder
// each imports into for a title, base the file name without extension.
var importers = []struct {
	name string
	run  func(src, root, title string) (string, error)
	dir  func(root, title string) string
	base func(title string) string
}{
	{
		name: "movie",
		run:  func(src, root, title string) (string, error) { return Movie(src, root, title, 2024) },
		dir:  func(root, title string) string { return filepath.Join(root, title+" (2024)") },
		base: func(title string) string { return title + " (2024)" },
	},
	{
		name: "episode",
		run:  func(src, root, title string) (string, error) { return Episode(src, root, title, 2024, 1, 2) },
		dir:  func(root, title string) string { return filepath.Join(root, title+" (2024)", "Season 01") },
		base: func(title string) string { return title + " (2024) - S01E02" },
	},
}

func TestImportKeepsSidecarFiles(t *testing.T) {
	for _, imp := range importers {
		t.Run(imp.name, func(t *testing.T) {
			root := t.TempDir()
			dir := imp.dir(root, "Keep")
			base := imp.base("Keep")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			sidecars := []string{base + ".en.srt", base + ".srt", base + ".nfo", base + "-poster.jpg", base + ".sample.mkv"}
			for _, name := range sidecars {
				writeSourceFile(t, dir, name, name)
			}
			writeSourceFile(t, dir, base+".AVI", "old")

			src := writeSourceFile(t, t.TempDir(), "new.mkv", "new")
			dest, err := imp.run(src, root, "Keep")
			if err != nil {
				t.Fatalf("import: %v", err)
			}
			assertSameContent(t, src, dest)
			// The old .AVI is gone; every sidecar remains.
			assertDirContains(t, dir, append(sidecars, base+".mkv")...)
		})
	}
}

func TestImportFailureKeepsOldVideo(t *testing.T) {
	// How the source is broken between the initial stat and the copy.
	breakages := map[string]func(src string) error{
		"source cannot be opened": os.Remove,
		// A directory opens fine but fails on the first read.
		"copy fails part way": func(src string) error {
			if err := os.Remove(src); err != nil {
				return err
			}
			return os.Mkdir(src, 0o755)
		},
	}
	for _, imp := range importers {
		for breakage, breakSource := range breakages {
			for _, newExt := range []string{".mkv", ".mp4"} {
				t.Run(imp.name+"/"+breakage+"/"+newExt, func(t *testing.T) {
					root := t.TempDir()
					oldSrc := writeSourceFile(t, t.TempDir(), "old.mkv", "old")
					oldDest, err := imp.run(oldSrc, root, "Fail")
					if err != nil {
						t.Fatalf("first import: %v", err)
					}
					stubLink(t, func(src, _ string) error {
						if err := breakSource(src); err != nil {
							t.Fatalf("breaking source: %v", err)
						}
						return errors.New("link failed")
					})

					src := writeSourceFile(t, t.TempDir(), "new"+newExt, "new")
					if _, err := imp.run(src, root, "Fail"); err == nil {
						t.Fatal("expected the import to fail")
					}
					assertSameContent(t, oldSrc, oldDest)
					assertDirContains(t, imp.dir(root, "Fail"), filepath.Base(oldDest))
				})
			}
		}
	}
}

func TestImportCopyFallbackReplacesOldVideo(t *testing.T) {
	stubLink(t, func(string, string) error { return errors.New("cross-device link") })
	for _, imp := range importers {
		t.Run(imp.name, func(t *testing.T) {
			root := t.TempDir()
			srcDir := t.TempDir()
			if _, err := imp.run(writeSourceFile(t, srcDir, "old.mkv", "old"), root, "Copy"); err != nil {
				t.Fatalf("first import: %v", err)
			}
			src := writeSourceFile(t, srcDir, "new.mkv", "new")
			dest, err := imp.run(src, root, "Copy")
			if err != nil {
				t.Fatalf("import: %v", err)
			}
			assertSameContent(t, src, dest)
			assertDirContains(t, imp.dir(root, "Copy"), filepath.Base(dest))
		})
	}
}

func TestImportBracketedTitle(t *testing.T) {
	for _, imp := range importers {
		t.Run(imp.name, func(t *testing.T) {
			root := t.TempDir()
			// As a glob, "[REC]" would match the neighbour "R" and miss itself.
			dir := imp.dir(root, "[REC]")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			neighbour := imp.base("R") + ".mkv"
			writeSourceFile(t, dir, neighbour, "neighbour")
			writeSourceFile(t, dir, imp.base("[REC]")+".avi", "old")

			src := writeSourceFile(t, t.TempDir(), "new.mkv", "new")
			dest, err := imp.run(src, root, "[REC]")
			if err != nil {
				t.Fatalf("import: %v", err)
			}
			assertSameContent(t, src, dest)
			assertDirContains(t, dir, neighbour, filepath.Base(dest))
		})
	}
}

func TestImportRepeatLeavesNoTempFile(t *testing.T) {
	for _, imp := range importers {
		t.Run(imp.name, func(t *testing.T) {
			root := t.TempDir()
			src := writeSourceFile(t, t.TempDir(), "video.mkv", "bytes")
			var dest string
			for range 2 {
				var err error
				if dest, err = imp.run(src, root, "Again"); err != nil {
					t.Fatalf("import: %v", err)
				}
			}
			assertDirContains(t, imp.dir(root, "Again"), filepath.Base(dest))

			// Importing the library file onto itself must not destroy it.
			if _, err := imp.run(dest, root, "Again"); err != nil {
				t.Fatalf("import of destination: %v", err)
			}
			assertSameContent(t, src, dest)
			assertDirContains(t, imp.dir(root, "Again"), filepath.Base(dest))
		})
	}
}


func stubLink(t *testing.T, fn func(src, dest string) error) {
	t.Helper()
	orig := mediamanage.LinkFile
	mediamanage.LinkFile = fn
	t.Cleanup(func() { mediamanage.LinkFile = orig })
}

func assertDirContains(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s contains %q, want %q", dir, got, want)
	}
}

func assertSameContent(t *testing.T, src, dest string) {
	t.Helper()
	want, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading source: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("reading destination: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("destination content = %q, want %q", got, want)
	}
}

func assertHardlinked(t *testing.T, src, dest string) {
	t.Helper()
	srcInfo, err := os.Stat(src)
	if err != nil {
		t.Fatalf("statting source: %v", err)
	}
	destInfo, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("statting destination: %v", err)
	}
	if !os.SameFile(srcInfo, destInfo) {
		t.Error("expected destination to be a hardlink of the source (same inode), it was not")
	}
}

func TestRenameMovieReplacesNothing(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "heat.1080p.mkv"), filepath.Join(dir, "Heat (1995).mkv")
	other := filepath.Join(dir, "Heat (1995).mp4")
	for _, p := range []string{src, dest, other} {
		if err := os.WriteFile(p, []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := RenameMovie(src, dir, "Heat", 1995, 1); !errors.Is(err, ErrDestinationExists) {
		t.Fatalf("err = %v", err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if got, err := RenameMovie(src, dir, "Heat", 1995, 1); err != nil || got != dest {
		t.Fatalf("renamed to %q, %v", got, err)
	}
	// A video of the same name in another container is left alone.
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

// The default naming, as a title and year are imported with it.
func Movie(src, root, title string, year int) (string, error) {
	m := naming.Movie{Title: title, Year: year}
	return MovieInto(src, MovieFolder(root, m), m, naming.File{})
}

func Episode(src, root, title string, year, season, episode int) (string, error) {
	s := naming.Series{Title: title, Year: year}
	return EpisodeInto(src, SeriesDir(root, s), s, []naming.Episode{{Season: season, Number: episode}}, naming.File{}, true)
}

func RenameMovie(src, dir, title string, year, version int) (string, error) {
	dest := MovieRenamePath(src, dir, naming.Movie{Title: title, Year: year, Version: version}, naming.File{})
	return dest, Rename(src, dest)
}

func TestImportFollowsMediaManagement(t *testing.T) {
	root, downloads, bin := t.TempDir(), t.TempDir(), t.TempDir()
	config := naming.Default()
	config.StandardEpisodeFormat = "{Series.Title}.S{season:00}E{episode:00}.{Quality.Title}"
	config.SeasonFolderFormat = "S{season}"
	naming.Set(config)
	settings := mediamanage.Default()
	settings.ImportExtraFiles, settings.RecycleBin = true, bin
	settings.UserRejectedExtensions = "exe"
	mediamanage.Set(settings)
	t.Cleanup(func() { naming.Set(naming.Default()); mediamanage.Set(mediamanage.Default()) })

	src := writeSourceFile(t, downloads, "show.mkv", "new")
	writeSourceFile(t, downloads, "show.en.srt", "subtitle")
	s := naming.Series{Title: "Some Show", Year: 2023}
	eps := []naming.Episode{{Season: 1, Number: 2}}
	dest, err := EpisodeInto(src, SeriesDir(root, s), s, eps, naming.File{Quality: "SDTV"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "Some Show (2023)", "S1", "Some.Show.S01E02.SDTV.mkv"); dest != want {
		t.Fatalf("dest = %s", dest)
	}
	assertDirContains(t, filepath.Dir(dest), "Some.Show.S01E02.SDTV.mkv", "Some.Show.S01E02.SDTV.en.srt")

	better, err := EpisodeInto(writeSourceFile(t, downloads, "better.mkv", "better"), SeriesDir(root, s), s, eps, naming.File{Quality: "WEBDL-1080p"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveReplaced(better, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bin, "S1", filepath.Base(dest))); err != nil {
		t.Fatal("the replaced file was not recycled:", err)
	}

	if _, err := Movie(writeSourceFile(t, downloads, "virus.exe", "x"), root, "Heat", 1995); err != ErrRejectedExtension {
		t.Fatal(err)
	}
}

// A release which is not a video is never placed, and the file it claims to
// upgrade stays (#611).
func TestImportRefusesAnythingButVideo(t *testing.T) {
	root, downloads := t.TempDir(), t.TempDir()
	held, err := Movie(writeSourceFile(t, downloads, "held.mkv", "good film"), root, "Film", 2024)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Film.2024.2160p.WEB-DL.mkv.exe", "Film.2160p.iso", "Film.img", "Film.vob", "Film.scr", "Film.lnk", "Film.zipx", "Film.rar", "Film.srt", "Film"} {
		src := writeSourceFile(t, downloads, name, "not a film")
		if _, err := Movie(src, root, "Film", 2024); err != ErrRejectedExtension {
			t.Errorf("%s: err = %v, want ErrRejectedExtension", name, err)
		}
		entries, err := os.ReadDir(filepath.Dir(held))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != filepath.Base(held) {
			t.Errorf("%s: the movie's folder holds %v", name, entries)
		}
	}
}
