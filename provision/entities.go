package provision

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// Entity has type, id, and raw data.
type Entity struct {
	Type        string
	ID          string
	Data        map[string]interface{}
	ReverseRefs []string
}

func (e *Entity) RelatedRefs() []string {
	r, _ := e.Data["related"].([]interface{})
	out := make([]string, 0, len(r))
	for _, x := range r {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (e *Entity) DisplayName() string {
	tbl, ok := e.Data[e.Type].(map[string]interface{})
	if !ok {
		return ""
	}
	s, _ := tbl["display_name"].(string)
	return s
}

// LoadEntities loads entities for the given types.
func LoadEntities(repoRoot string, entityTypes []string) (map[string]map[string]*Entity, error) {
	root := filepath.Join(repoRoot, "entities")
	out := make(map[string]map[string]*Entity)
	for _, typ := range entityTypes {
		out[typ] = make(map[string]*Entity)
		dir := filepath.Join(root, typ)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if len(name) < 5 || name[len(name)-5:] != ".toml" {
				continue
			}
			id := name[:len(name)-5]
			path := filepath.Join(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var raw map[string]interface{}
			if err := toml.Unmarshal(data, &raw); err != nil {
				continue
			}
			if _, has := raw[typ]; !has {
				continue
			}
			entityID := id
			out[typ][entityID] = &Entity{Type: typ, ID: entityID, Data: raw}
		}
	}
	return out, nil
}

// BuildReverseRefs fills ReverseRefs for all entities.
func BuildReverseRefs(store map[string]map[string]*Entity) {
	for _, byID := range store {
		for _, e := range byID {
			for _, ref := range e.RelatedRefs() {
				target := GetEntityByRef(store, ref)
				if target != nil {
					myRef := e.Type + ":" + e.ID
					target.ReverseRefs = append(target.ReverseRefs, myRef)
				}
			}
		}
	}
}

// GetEntityByRef resolves "type:id" to *Entity.
func GetEntityByRef(store map[string]map[string]*Entity, ref string) *Entity {
	for i := 0; i < len(ref); i++ {
		if ref[i] == ':' {
			typ, id := ref[:i], ref[i+1:]
			if byID := store[typ]; byID != nil {
				return byID[id]
			}
			return nil
		}
	}
	return nil
}

// ListRelatedEntities returns direct related entities.
func ListRelatedEntities(store map[string]map[string]*Entity, e *Entity, reverse bool) []*Entity {
	var refs []string
	if reverse {
		refs = e.ReverseRefs
	} else {
		refs = e.RelatedRefs()
	}
	var out []*Entity
	for _, ref := range refs {
		if e2 := GetEntityByRef(store, ref); e2 != nil {
			out = append(out, e2)
		}
	}
	return out
}

// TraverseRelatedEntities yields related entities.
func TraverseRelatedEntities(store map[string]map[string]*Entity, e *Entity, forwardRefs, reverseRefs bool, entityTypes []string) []*Entity {
	visited := make(map[*Entity]bool)
	var result []*Entity
	var visit func(*Entity, int)
	visit = func(current *Entity, depth int) {
		if visited[current] {
			return
		}
		visited[current] = true
		if depth > 0 {
			match := len(entityTypes) == 0
			for _, t := range entityTypes {
				if current.Type == t {
					match = true
					break
				}
			}
			if match {
				result = append(result, current)
			}
		}
		if forwardRefs {
			for _, next := range ListRelatedEntities(store, current, false) {
				visit(next, depth+1)
			}
		}
		if reverseRefs {
			for _, next := range ListRelatedEntities(store, current, true) {
				visit(next, depth+1)
			}
		}
	}
	visit(e, 0)
	return result
}

// PackageAtoms returns package_atoms from image-combo entity.
func (e *Entity) PackageAtoms() []string {
	tbl, ok := e.Data[e.Type].(map[string]interface{})
	if !ok {
		return nil
	}
	pa, _ := tbl["package_atoms"].([]interface{})
	out := make([]string, 0, len(pa))
	for _, x := range pa {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (e *Entity) PostinstMsgID() string {
	tbl, ok := e.Data[e.Type].(map[string]interface{})
	if !ok {
		return ""
	}
	s, _ := tbl["postinst_msgid"].(string)
	return s
}

// IterEntities returns all entities of the given type(s).
func IterEntities(store map[string]map[string]*Entity, types []string) []*Entity {
	var out []*Entity
	if len(types) == 0 {
		for _, byID := range store {
			for _, e := range byID {
				out = append(out, e)
			}
		}
		return out
	}
	for _, typ := range types {
		for _, e := range store[typ] {
			out = append(out, e)
		}
	}
	return out
}
