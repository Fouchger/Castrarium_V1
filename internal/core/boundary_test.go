package core_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/Fouchger/Castrarium/"

// No core package may reach the HTTP layer, directly or through another package.
func TestCoreNeverImportsHTTPAPI(t *testing.T) {
	root := filepath.Join("..", "..")
	// from[p] is the package that first led to p.
	from := map[string]string{}
	var queue []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dir := "internal/core"
			if path != "." {
				dir += "/" + filepath.ToSlash(path)
			}
			from[dir] = ""
			queue = append(queue, dir)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				local, ok := strings.CutPrefix(imported, module)
				if _, seen := from[local]; !ok || seen {
					continue
				}
				from[local] = dir
				queue = append(queue, local)
			}
		}
	}

	if _, ok := from["internal/httpapi"]; ok {
		chain := "internal/httpapi"
		for p := from[chain]; p != ""; p = from[p] {
			chain = p + " -> " + chain
		}
		t.Fatalf("core reaches the HTTP layer: %s", chain)
	}
}
