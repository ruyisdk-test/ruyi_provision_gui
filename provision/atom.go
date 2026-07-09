package provision

import (
	"fmt"
	"strings"
)

type AtomKind string

const (
	AtomName AtomKind = "name"
	AtomExpr AtomKind = "expr"
	AtomSlug AtomKind = "slug"
)

type Atom struct {
	Raw         string
	Kind        AtomKind
	Category    string
	Name        string
	Slug        string
	Constraints []VersionConstraint
}

type VersionConstraint struct {
	Op      string
	Version string
}

func ParseAtom(s string) (*Atom, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty atom")
	}
	if strings.HasPrefix(s, "slug:") {
		return &Atom{Raw: s, Kind: AtomSlug, Slug: strings.TrimPrefix(s, "slug:")}, nil
	}

	name := s
	expr := ""
	if strings.HasPrefix(name, "name:") {
		name = strings.TrimPrefix(name, "name:")
	}
	if i := strings.Index(name, "("); i >= 0 {
		if !strings.HasSuffix(name, ")") {
			return nil, fmt.Errorf("invalid atom expression %q", s)
		}
		expr = strings.TrimSuffix(name[i+1:], ")")
		name = name[:i]
	}
	if name == "" || strings.ContainsAny(name, ":()") {
		return nil, fmt.Errorf("invalid atom %q", s)
	}

	category, pkgName := splitPackageName(name)
	atom := &Atom{Raw: s, Kind: AtomName, Category: category, Name: pkgName}
	if expr != "" {
		constraints, err := parseVersionConstraints(expr)
		if err != nil {
			return nil, err
		}
		atom.Kind = AtomExpr
		atom.Constraints = constraints
	}
	return atom, nil
}

func splitPackageName(name string) (string, string) {
	parts := strings.SplitN(name, "/", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", name
}

func parseVersionConstraints(expr string) ([]VersionConstraint, error) {
	parts := strings.Split(expr, ",")
	constraints := make([]VersionConstraint, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		op := "=="
		version := part
		for _, candidate := range []string{"==", "!=", ">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(part, candidate) {
				op = candidate
				version = strings.TrimSpace(strings.TrimPrefix(part, candidate))
				break
			}
		}
		if op == "=" {
			op = "=="
		}
		if version == "" {
			return nil, fmt.Errorf("invalid version constraint %q", part)
		}
		constraints = append(constraints, VersionConstraint{Op: op, Version: version})
	}
	return constraints, nil
}

func (a *Atom) Matches(m *BoundManifest) bool {
	if a == nil || m == nil {
		return false
	}
	if a.Kind == AtomSlug {
		return a.Slug != "" && m.Slug() == a.Slug
	}
	if a.Category != "" && a.Category != m.Category {
		return false
	}
	if a.Name != m.Name {
		return false
	}
	for _, constraint := range a.Constraints {
		if !constraint.Matches(m.Version) {
			return false
		}
	}
	return true
}

func (c VersionConstraint) Matches(version string) bool {
	cmp := CompareVersions(version, c.Version)
	switch c.Op {
	case "==":
		return cmp == 0
	case "!=":
		return cmp != 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	default:
		return false
	}
}
