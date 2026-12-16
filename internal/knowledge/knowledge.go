// Package knowledge models the knowledge layers that reach one destination.
//
// The base layer (main) always applies; a repository may add one more layer
// (repos[].knowledge). A Set keeps them in order, base first, and resolves the
// union of their skill selections and expose globs.
package knowledge

import "github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/format"

// MainName is the base knowledge that always applies.
const MainName = "main"

// Layer is one resolved knowledge: its name plus the selections that matter
// when materializing.
type Layer struct {
	Name   string
	Skills []string
	Expose format.Expose
}

// Set is the ordered stack of layers for one destination. Layers[0] is the base
// (main); an additional layer, when present, comes last and wins name clashes.
type Set struct {
	Layers []Layer
	// IndexPath is the absolute path of the generated project-mode index. It is
	// only referenced by project-mode instruction files.
	IndexPath string
}

// Main builds a Set with only the base layer.
func Main(k format.Knowledge) Set {
	return Set{Layers: []Layer{{
		Name:   MainName,
		Skills: append([]string(nil), k.Skills...),
		Expose: k.Expose,
	}}}
}

// Names returns the layer names in order.
func (s Set) Names() []string {
	names := make([]string, 0, len(s.Layers))
	for _, layer := range s.Layers {
		names = append(names, layer.Name)
	}
	return names
}

// IsMainOnly reports whether the set has no layer beyond the base.
func (s Set) IsMainOnly() bool {
	return len(s.Layers) <= 1
}

// Skills returns the union of the selections. "*" in any layer selects the
// whole pool, so it wins over explicit lists.
func (s Set) Skills() []string {
	seen := map[string]bool{}
	var ids []string
	for _, layer := range s.Layers {
		for _, id := range layer.Skills {
			if id == "*" {
				return []string{"*"}
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// SelectsAll reports whether the union selects the whole pool.
func (s Set) SelectsAll() bool {
	skills := s.Skills()
	return len(skills) == 1 && skills[0] == "*"
}

// Expose returns the union of the expose globs, keeping their order.
func (s Set) Expose() format.Expose {
	seenDocs := map[string]bool{}
	seenTools := map[string]bool{}
	var expose format.Expose
	for _, layer := range s.Layers {
		for _, glob := range layer.Expose.Documents {
			if seenDocs[glob] {
				continue
			}
			seenDocs[glob] = true
			expose.Documents = append(expose.Documents, glob)
		}
		for _, glob := range layer.Expose.Tools {
			if seenTools[glob] {
				continue
			}
			seenTools[glob] = true
			expose.Tools = append(expose.Tools, glob)
		}
	}
	return expose
}
