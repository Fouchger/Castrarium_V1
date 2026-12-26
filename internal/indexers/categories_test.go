package indexers

import (
	"strings"
	"testing"
)

func TestCategories(t *testing.T) {
	for name, want := range map[string]int{"Movies": 2000, "Movies/HD": 2040, "TV/Anime": 5070, "Audio/MP3": 3010, "TV/Nope": 5000, "Nope": 0} {
		if got := CategoryID(name); got != want {
			t.Errorf("CategoryID(%q) = %d, want %d", name, got, want)
		}
	}
	tree := CategoriesFor([]int{5040, 2000})
	if len(tree) != 2 || tree[0].Name != "Movies" || len(tree[1].SubCategories) != 1 {
		t.Errorf("CategoriesFor = %+v", tree)
	}
	if !MatchesCategories([]int{2040}, []int{2000}) || MatchesCategories([]int{2000}, []int{2040}) {
		t.Error("MatchesCategories: a parent accepts its children, not the reverse")
	}
}

func TestReleaseFromItemAndFeed(t *testing.T) {
	item := rssItem{Title: "A & B", Link: "magnet:?xt=urn:btih:abc", GUID: "javascript:alert(1)"}
	item.Attrs = append(item.Attrs, struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	}{"seeders", "3"}, struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	}{"peers", "5"})
	r := releaseFromItem(item)
	if r.InfoURL != "" || r.MagnetURL == "" || *r.Seeders != 3 || *r.Leechers != 2 {
		t.Errorf("release = %+v", r)
	}
	body, err := FeedXML("x", []Release{r})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<title>A &amp; B</title>", `<torznab:attr name="peers" value="5">`, "magneturl"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("feed lacks %s:\n%s", want, body)
		}
	}
}
