package db

import (
	"testing"
	"testing/fstest"
)

func TestSQLFileNames_FiltersAndSorts(t *testing.T) {
	fsys := fstest.MapFS{
		"README.md":       {Data: []byte("not a migration")},
		"0002_second.sql": {Data: []byte("-- second")},
		"0001_first.sql":  {Data: []byte("-- first")},
		"notes.txt":       {Data: []byte("ignore me")},
	}

	names, err := sqlFileNames(fsys)
	if err != nil {
		t.Fatalf("sqlFileNames() returned error: %v", err)
	}

	want := []string{"0001_first.sql", "0002_second.sql"}
	if len(names) != len(want) {
		t.Fatalf("sqlFileNames() = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("sqlFileNames()[%d] = %q, want %q", i, names[i], want[i])
		}
	}
}

func TestSQLFileNames_Empty(t *testing.T) {
	fsys := fstest.MapFS{
		"README.md": {Data: []byte("placeholder, no migrations yet")},
	}

	names, err := sqlFileNames(fsys)
	if err != nil {
		t.Fatalf("sqlFileNames() returned error: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("sqlFileNames() = %v, want empty", names)
	}
}
