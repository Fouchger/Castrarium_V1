package definition

import (
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"

	"github.com/Fouchger/Castrarium/internal/indexers/category"
)

// Load parses a single definition from r. It validates just enough to fail fast on a malformed
// definition (missing ID, no search paths, a row selector with no fields) -- not full semantic
// validation of every selector, which can only really be confirmed by actually running a search
// against the live site.
func Load(r io.Reader) (*Definition, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading definition: %w", err)
	}

	var def Definition
	if err := yaml.Unmarshal(raw, &def); err != nil {
		return nil, fmt.Errorf("parsing definition YAML: %w", err)
	}

	if err := def.resolveCategories(); err != nil {
		return nil, fmt.Errorf("resolving categories: %w", err)
	}

	if err := def.validate(); err != nil {
		return nil, fmt.Errorf("invalid definition: %w", err)
	}

	return &def, nil
}

// resolveCategories looks up each category mapping's CatName against the standard Torznab
// category table, failing loudly on a name the table doesn't recognize -- that's a real mistake
// in the definition (a typo, or a name that isn't part of the standard), not something to paper
// over by mapping to nothing.
func (d *Definition) resolveCategories() error {
	for i, m := range d.Caps.CategoryMappings {
		id, ok := category.IDByName(m.CatName)
		if !ok {
			return fmt.Errorf("category mapping %d: %q is not a recognized standard category name", i, m.CatName)
		}
		d.Caps.CategoryMappings[i].TorznabCatID = id
	}
	return nil
}

func (d *Definition) validate() error {
	if d.ID == "" {
		return fmt.Errorf("id is required")
	}
	if d.Name == "" {
		return fmt.Errorf("name is required")
	}
	if len(d.Links) == 0 {
		return fmt.Errorf("at least one link is required")
	}
	if len(d.Search.Paths) == 0 {
		return fmt.Errorf("search.paths must have at least one entry")
	}
	if d.Search.Rows.Selector == "" {
		return fmt.Errorf("search.rows.selector is required")
	}
	if len(d.Search.Fields) == 0 {
		return fmt.Errorf("search.fields must have at least one entry")
	}
	if _, ok := d.Search.Fields.Get("title"); !ok {
		return fmt.Errorf(`search.fields must include "title"`)
	}
	if d.Login != nil {
		if d.Login.Path == "" {
			return fmt.Errorf("login.path is required when login is set")
		}
	}
	return nil
}
