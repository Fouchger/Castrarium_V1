// Package definitions embeds Castrarium's bundled indexer definitions -- translated data, not
// code; see /THIRD_PARTY_LICENSES/jackett/NOTICE.md for the attribution regime governing the
// jackett/ subdirectory's contents, and internal/indexers/definition for the engine that
// interprets them.
package definitions

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"github.com/Fouchger/Castrarium/internal/indexers/definition"
)

//go:embed jackett/*.yaml
var jackettFS embed.FS

// LoadJackett parses every embedded Jackett-derived definition, returning them keyed by ID. A
// malformed definition fails the whole load -- these ship with the binary, so a bad one is a bug
// caught at build/test time (see embed_test.go), never something a user encounters at runtime.
func LoadJackett() (map[string]*definition.Definition, error) {
	entries, err := fs.ReadDir(jackettFS, "jackett")
	if err != nil {
		return nil, fmt.Errorf("reading embedded jackett definitions: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	defs := make(map[string]*definition.Definition, len(names))
	for _, name := range names {
		f, err := jackettFS.Open("jackett/" + name)
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", name, err)
		}
		def, err := definition.Load(f)
		closeErr := f.Close()
		if err != nil {
			return nil, fmt.Errorf("loading %s: %w", name, err)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("closing %s: %w", name, closeErr)
		}
		if _, dup := defs[def.ID]; dup {
			return nil, fmt.Errorf("duplicate definition id %q (file %s)", def.ID, name)
		}
		defs[def.ID] = def
	}
	return defs, nil
}
