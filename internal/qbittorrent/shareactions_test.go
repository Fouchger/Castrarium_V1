package qbittorrent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
)

func TestSetCategoriesNeverSavesFileRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "categories.json")
	in := map[string]Category{
		"a": {ShareLimitAction: "RemoveWithContent"},
		"b": {ShareLimitAction: "Remove"},
	}
	if !RemovesFiles(in) {
		t.Fatal("RemovesFiles = false for a category which removes content")
	}
	if err := SetCategories(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := GetCategories(path)
	if err != nil {
		t.Fatal(err)
	}
	if out["a"].ShareLimitAction != "Stop" {
		t.Errorf("a = %q, want Stop", out["a"].ShareLimitAction)
	}
	// Removing the torrent alone leaves the data.
	if out["b"].ShareLimitAction != "Remove" {
		t.Errorf("b = %q, want Remove", out["b"].ShareLimitAction)
	}
	if RemovesFiles(out) {
		t.Error("RemovesFiles = true after saving")
	}
}

func TestDisableFileRemoval(t *testing.T) {
	for _, test := range []struct {
		act  string
		want bool
	}{{"0", false}, {"1", false}, {"3", true}} {
		var sent string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v2/app/preferences":
				w.Write([]byte(`{"max_ratio_act":` + test.act + `}`))
			case "/api/v2/app/setPreferences":
				sent = r.FormValue("json")
			default:
				t.Errorf("unexpected path %s", r.URL.Path)
			}
		}))
		changed, err := NewClient(server.URL).DisableFileRemoval(context.Background())
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if changed != test.want {
			t.Errorf("action %s: changed = %v, want %v", test.act, changed, test.want)
		}
		if test.want && sent != `{"max_ratio_act":0}` {
			t.Errorf("action %s: sent %q", test.act, sent)
		}
		if !test.want && sent != "" {
			t.Errorf("action %s: preferences written: %q", test.act, sent)
		}
	}
}

func TestSavePaths(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/app/preferences":
			w.Write([]byte(`{"save_path":"/data/downloads/others"}`))
		case "/api/v2/torrents/categories":
			w.Write([]byte(`{"radarr-download":{"name":"radarr-download","savePath":"/data/downloads/radarr"},"x":{"name":"x","savePath":""}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	got, err := NewClient(server.URL).SavePaths(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{"/data/downloads/others", "/data/downloads/radarr"}
	if !slices.Equal(got, want) {
		t.Errorf("SavePaths = %v, want %v", got, want)
	}
}
