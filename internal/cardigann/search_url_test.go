package cardigann

import "testing"

func TestBuildSearchURLEscapesKeywords(t *testing.T) {
	cases := []struct{ path, want string }{
		{"search?q={{ .Keywords }}", "https://x.test/search?q=Law+%26+Order+%2350%25"},
		{"search/{{ .Keywords }}/1/", "https://x.test/search/Law%20&%20Order%20%2350%25/1/"},
	}
	for _, c := range cases {
		def := &Definition{ID: "x", Links: []string{"https://x.test/"}}
		def.Search.Paths = append(def.Search.Paths, SearchPath{Path: c.path})
		got, err := BuildSearchURL(def, Query{Keywords: "Law & Order #50%"}, nil)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.path, got, err, c.want)
		}
	}
}
