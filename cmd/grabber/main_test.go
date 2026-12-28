package main

import (
	"go/build"
	"slices"
	"testing"
)

// The app's job queue has one consumer. A second one takes tasks it has no
// handler for and fails them (#596).
func TestGrabberDoesNotConsumeTheAppQueue(t *testing.T) {
	for _, dir := range []string{".", "../../internal/grabber"} {
		pkg, err := build.ImportDir(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"github.com/Fouchger/Castrarium/internal/jobqueue", "github.com/hibiken/asynq"} {
			if slices.Contains(pkg.Imports, banned) {
				t.Errorf("%s imports %s", pkg.ImportPath, banned)
			}
		}
	}
}
