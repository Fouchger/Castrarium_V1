package cardigann

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

// catalogFS embeds the bundled definitions directly into the binary, so
// LoadByID works from a compiled server with no source tree on disk — the
// package's own tests instead use Load against a real filesystem path,
// since `go test`'s working directory is this package's own source dir.
//
//go:embed catalog/*.yml
var catalogFS embed.FS

// CatalogEntry is a lightweight summary of one bundled definition, for
// populating Prowlarr-style "choose a site" picker (search + Protocol /
// Language / Privacy / Categories filters) without needing each
// definition's full search/field rules.
type CatalogEntry struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Language    string         `json:"language"`
	Privacy     string         `json:"privacy"`    // the definition's own `type:` field, e.g. "public".
	Protocol    string         `json:"protocol"`   // every Cardigann catalog entry today is a torrent tracker.
	Categories  []string       `json:"categories"` // distinct top-level category names, e.g. "Movies", "TV".
	Settings    []SettingField `json:"settings,omitempty"` // credentials/options the Add Indexer UI must collect (#383), e.g. a private tracker's username/password.
	// SupportsInteractiveLogin tells the Add/Edit Indexer UI whether it can
	// offer a "Solve login interactively" button (#481/#439) next to this
	// definition's cookie field, instead of (or alongside) the user pasting
	// one by hand -- only possible for the method:cookie login mechanism,
	// since that's the only one Castrarium can hand a captured cookie
	// string to.
	SupportsInteractiveLogin bool `json:"supportsInteractiveLogin,omitempty"`
}

// SupportsInteractiveLogin reports whether def's login mechanism accepts a
// cookie obtained by any means -- including the interactive browser-solve
// flow (#481/#439) -- rather than a mechanism Castrarium itself drives
// (form/post/get), which an interactive session can't feed back into.
func SupportsInteractiveLogin(def *Definition) bool {
	return def.Login != nil && def.Login.Method == "cookie"
}

// ListCatalog returns every bundled definition's summary, sorted by name.
func ListCatalog() ([]CatalogEntry, error) {
	defs, err := loadAllEmbedded()
	if err != nil {
		return nil, err
	}
	out := make([]CatalogEntry, 0, len(defs))
	for _, def := range defs {
		out = append(out, CatalogEntry{
			ID:                       def.ID,
			Name:                     def.Name,
			Description:              def.Description,
			Language:                 def.Language,
			Privacy:                  def.Type,
			Protocol:                 "torrent",
			Categories:               topLevelCategories(def.Caps.CategoryMappings),
			Settings:                 def.Settings,
			SupportsInteractiveLogin: SupportsInteractiveLogin(def),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// topLevelCategories reduces a definition's category mappings (e.g.
// "Movies/HD", "TV/Anime") to their distinct top-level names ("Movies",
// "TV"), sorted, for a compact filter/display value that doesn't need the
// full Torznab category tree.
func topLevelCategories(mappings []CategoryMapping) []string {
	seen := make(map[string]bool)
	out := []string{} // never nil: encodes as JSON "[]", not "null", for the frontend's own [].
	for _, m := range mappings {
		top := m.Cat
		if i := strings.IndexByte(top, '/'); i >= 0 {
			top = top[:i]
		}
		if top == "" || seen[top] {
			continue
		}
		seen[top] = true
		out = append(out, top)
	}
	sort.Strings(out)
	return out
}

// LoadByID returns the bundled definition whose own `id:` field matches id
// (not necessarily its filename).
func LoadByID(id string) (*Definition, error) {
	defs, err := loadAllEmbedded()
	if err != nil {
		return nil, err
	}
	for _, def := range defs {
		if def.ID == id {
			return def, nil
		}
	}
	return nil, fmt.Errorf("cardigann: unknown catalog id %q", id)
}

func loadAllEmbedded() ([]*Definition, error) {
	files, err := catalogFS.ReadDir("catalog")
	if err != nil {
		return nil, fmt.Errorf("cardigann: read catalog: %w", err)
	}
	out := make([]*Definition, 0, len(files))
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".yml") {
			continue
		}
		data, err := catalogFS.ReadFile("catalog/" + f.Name())
		if err != nil {
			return nil, fmt.Errorf("cardigann: read %s: %w", f.Name(), err)
		}
		def, err := parseDefinition(data, f.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, def)
	}
	return out, nil
}
