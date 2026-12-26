// The standard Newznab/Torznab category tree, as used by Prowlarr's own
// NewznabStandardCategory (https://github.com/Prowlarr/Prowlarr, GPL-3.0 --
// see THIRD_PARTY_LICENSES/prowlarr/NOTICE.md), trimmed to the categories a
// definition or a Torznab feed commonly names.
package indexers

import (
	"sort"
	"strings"
)

// Category is one node of the standard category tree.
type Category struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	SubCategories []Category `json:"subCategories,omitempty"`
}

var categoryTree = []struct {
	id   int
	name string
	subs []string // "offset:Name"
}{
	{1000, "Console", []string{"10:NDS", "20:PSP", "30:Wii", "40:XBox", "50:XBox 360", "80:PS3", "180:PS4"}},
	{2000, "Movies", []string{"10:Foreign", "20:Other", "30:SD", "40:HD", "45:UHD", "50:BluRay", "60:3D", "70:DVD", "80:WEB-DL"}},
	{3000, "Audio", []string{"10:MP3", "20:Video", "30:Audiobook", "40:Lossless", "50:Other", "60:Foreign"}},
	{4000, "PC", []string{"10:0day", "20:ISO", "30:Mac", "40:Mobile-Other", "50:Games", "60:Mobile-iOS", "70:Mobile-Android"}},
	{5000, "TV", []string{"10:WEB-DL", "20:Foreign", "30:SD", "40:HD", "45:UHD", "50:Other", "60:Sport", "70:Anime", "80:Documentary"}},
	{6000, "XXX", []string{"10:DVD", "20:WMV", "30:XviD", "40:x264", "45:UHD", "50:Pack", "60:ImageSet", "70:Other", "80:SD", "90:WEB-DL"}},
	{7000, "Books", []string{"10:Mags", "20:EBook", "30:Comics", "40:Technical", "50:Other", "60:Foreign"}},
	{8000, "Other", []string{"10:Misc", "20:Hashed"}},
}

// StandardCategories returns the whole tree.
func StandardCategories() []Category {
	out := make([]Category, 0, len(categoryTree))
	for _, p := range categoryTree {
		c := Category{ID: p.id, Name: p.name}
		for _, s := range p.subs {
			offset, name, _ := strings.Cut(s, ":")
			n := 0
			for _, r := range offset {
				n = n*10 + int(r-'0')
			}
			c.SubCategories = append(c.SubCategories, Category{ID: p.id + n, Name: p.name + "/" + name})
		}
		out = append(out, c)
	}
	return out
}

// CategoryID maps a definition's category name ("TV/Anime") to its standard
// id, falling back to the parent for an unknown subcategory, and 0 if even
// that is unknown.
func CategoryID(name string) int {
	parent, _, _ := strings.Cut(name, "/")
	fallback := 0
	for _, p := range StandardCategories() {
		if !strings.EqualFold(p.Name, parent) {
			continue
		}
		fallback = p.ID
		for _, s := range p.SubCategories {
			if strings.EqualFold(s.Name, name) {
				return s.ID
			}
		}
	}
	return fallback
}

// CategoriesFor returns the parts of the tree that ids touch: each parent
// that is named itself or has a named child, with just those children.
func CategoriesFor(ids []int) []Category {
	want := make(map[int]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := []Category{}
	for _, p := range StandardCategories() {
		var subs []Category
		for _, s := range p.SubCategories {
			if want[s.ID] {
				subs = append(subs, s)
			}
		}
		if want[p.ID] || len(subs) > 0 {
			out = append(out, Category{ID: p.ID, Name: p.Name, SubCategories: subs})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// MatchesCategories reports whether a release in have satisfies a request for
// want: asking for a parent (2000) accepts any of its children.
func MatchesCategories(have, want []int) bool {
	if len(want) == 0 {
		return true
	}
	for _, w := range want {
		for _, h := range have {
			if h == w || (w%1000 == 0 && h/1000 == w/1000) {
				return true
			}
		}
	}
	return false
}
