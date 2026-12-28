package main

import (
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/Fouchger/Castrarium/"

// The app's job queue has one consumer. A second one takes tasks it has no
// handler for and fails them (#596). The grabber reaches the queue package
// through httpapi, so this checks that nothing it links starts a consumer.
func TestGrabberDoesNotConsumeTheAppQueue(t *testing.T) {
	root := filepath.Join("..", "..")
	seen := map[string]bool{}
	var walk func(dir string)
	walk = func(dir string) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		pkg, err := build.ImportDir(filepath.Join(root, dir), 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range pkg.GoFiles {
			source, err := os.ReadFile(filepath.Join(root, dir, file))
			if err != nil {
				t.Fatal(err)
			}
			// jobqueue itself is what is being called.
			if dir != "internal/jobqueue" {
				for _, call := range []string{"jobqueue.New(", "asynq.NewServer("} {
					if strings.Contains(string(source), call) {
						t.Errorf("%s/%s, which the grabber links, calls %s)", dir, file, call)
					}
				}
			}
		}
		for _, imported := range pkg.Imports {
			if local, ok := strings.CutPrefix(imported, module); ok {
				walk(local)
			}
		}
	}
	walk("cmd/grabber")
	if !seen["internal/grabber"] {
		t.Fatal("the walk did not reach internal/grabber")
	}
	// The app is where the consumer is; if this stops matching, so would the
	// check above.
	found := false
	_ = filepath.WalkDir(filepath.Join(root, "cmd", "server"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			source, _ := os.ReadFile(path)
			found = found || strings.Contains(string(source), "jobqueue.New(")
		}
		return err
	})
	if !found {
		t.Error("cmd/server no longer calls jobqueue.New: update this test")
	}
}
