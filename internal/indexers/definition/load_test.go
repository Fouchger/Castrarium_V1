package definition

import (
	"strings"
	"testing"
)

const validYAML = `
id: testsite
name: Test Site
description: a test site
language: en-US
type: public
links:
  - http://example.invalid
caps:
  categorymappings:
    - {id: "movies", cat: Movies, desc: Movies}
search:
  paths:
    - path: /search
      inputs:
        q: "{{ .Query.Keywords }}"
  rows:
    selector: "tr.torrent"
  fields:
    title:
      selector: "td.name a"
`

func TestLoad_Valid(t *testing.T) {
	def, err := Load(strings.NewReader(validYAML))
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if def.ID != "testsite" {
		t.Errorf("ID = %q, want %q", def.ID, "testsite")
	}
	if len(def.Caps.CategoryMappings) != 1 || def.Caps.CategoryMappings[0].TorznabCatID != 2000 {
		t.Errorf("CategoryMappings = %+v, want one mapping to 2000", def.Caps.CategoryMappings)
	}
}

func TestLoad_MissingID(t *testing.T) {
	bad := strings.Replace(validYAML, "id: testsite\n", "", 1)
	_, err := Load(strings.NewReader(bad))
	if err == nil {
		t.Fatal("Load() with no id: want an error, got nil")
	}
}

func TestLoad_NoSearchPaths(t *testing.T) {
	bad := strings.Replace(validYAML, "  paths:\n    - path: /search\n      inputs:\n        q: \"{{ .Query.Keywords }}\"\n", "  paths: []\n", 1)
	_, err := Load(strings.NewReader(bad))
	if err == nil {
		t.Fatal("Load() with no search paths: want an error, got nil")
	}
}

func TestLoad_NoTitleField(t *testing.T) {
	bad := strings.Replace(validYAML, "  fields:\n    title:\n      selector: \"td.name a\"\n", "  fields:\n    size:\n      selector: \"td.size\"\n", 1)
	_, err := Load(strings.NewReader(bad))
	if err == nil {
		t.Fatal("Load() with no title field: want an error, got nil")
	}
}

func TestLoad_MalformedYAML(t *testing.T) {
	_, err := Load(strings.NewReader("not: [valid"))
	if err == nil {
		t.Fatal("Load() with malformed YAML: want an error, got nil")
	}
}
