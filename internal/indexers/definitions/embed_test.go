package definitions

import "testing"

// TestLoadJackett_AllParse is the safety net for every embedded definition: a malformed YAML file
// or a category name that doesn't resolve against the standard table fails this test immediately,
// at build/test time -- never something a user discovers at runtime.
func TestLoadJackett_AllParse(t *testing.T) {
	defs, err := LoadJackett()
	if err != nil {
		t.Fatalf("LoadJackett() returned error: %v", err)
	}
	if len(defs) == 0 {
		t.Fatal("LoadJackett() returned no definitions")
	}
	for id, def := range defs {
		if def.ID != id {
			t.Errorf("definition keyed %q has ID %q", id, def.ID)
		}
	}
}
