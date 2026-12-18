package definition

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// UnmarshalYAML reads the fields: mapping directly off the YAML node instead of through a Go map,
// which is the only way to preserve declaration order (see FieldList's own doc comment for why
// that order matters).
func (fl *FieldList) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("fields must be a YAML mapping, got %v", node.Kind)
	}
	*fl = make(FieldList, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		var name string
		if err := node.Content[i].Decode(&name); err != nil {
			return fmt.Errorf("decoding field name: %w", err)
		}
		var f Field
		if err := node.Content[i+1].Decode(&f); err != nil {
			return fmt.Errorf("decoding field %q: %w", name, err)
		}
		*fl = append(*fl, NamedField{Name: name, Field: f})
	}
	return nil
}

// UnmarshalYAML accepts Args in any of the three shapes upstream definitions actually use: absent
// (no args), a bare scalar (wrapped as a single-element slice), or a sequence (each element
// stringified -- a sequence element can be a YAML int, e.g. split's index argument, not just a
// string).
func (f *Filter) UnmarshalYAML(node *yaml.Node) error {
	var raw struct {
		Name string    `yaml:"name"`
		Args yaml.Node `yaml:"args"`
	}
	if err := node.Decode(&raw); err != nil {
		return fmt.Errorf("decoding filter: %w", err)
	}
	f.Name = raw.Name
	f.Args = nil

	switch raw.Args.Kind {
	case 0: // key absent
	case yaml.ScalarNode:
		var v any
		if err := raw.Args.Decode(&v); err != nil {
			return fmt.Errorf("decoding filter %q args: %w", f.Name, err)
		}
		f.Args = []string{fmt.Sprint(v)}
	case yaml.SequenceNode:
		for _, item := range raw.Args.Content {
			var v any
			if err := item.Decode(&v); err != nil {
				return fmt.Errorf("decoding filter %q args: %w", f.Name, err)
			}
			f.Args = append(f.Args, fmt.Sprint(v))
		}
	default:
		return fmt.Errorf("filter %q: unsupported args shape %v", f.Name, raw.Args.Kind)
	}
	return nil
}
