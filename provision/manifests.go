package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Manifest is §6: package manifest.
type Manifest struct {
	Format        string                 `toml:"format"`
	Kind          []string               `toml:"kind"`
	Metadata      map[string]interface{} `toml:"metadata"`
	Distfiles     []DistfileDecl         `toml:"distfiles"`
	Blob          *BlobDecl              `toml:"blob"`
	Provisionable *ProvisionableDecl     `toml:"provisionable"`
}

type DistfileDecl struct {
	Name             string            `toml:"name"`
	URLs             []string          `toml:"urls,omitempty"`
	Restrict         []string          `toml:"restrict,omitempty"`
	Size             int64             `toml:"size"`
	Checksums        map[string]string `toml:"checksums"`
	Unpack           string            `toml:"unpack,omitempty"`
	StripComponents  *int              `toml:"strip_components,omitempty"`
	PrefixesToUnpack []string          `toml:"prefixes_to_unpack,omitempty"`
}

type BlobDecl struct {
	Distfiles []string `toml:"distfiles"`
}

type ProvisionableDecl struct {
	PartitionMap map[string]string `toml:"partition_map"`
	Strategy     string            `toml:"strategy"`
}

type BoundManifest struct {
	Category string
	Name     string
	Version  string
	*Manifest
}

func (b *BoundManifest) NameForInstallation() string {
	return b.Name + "-" + b.Version
}

func (b *BoundManifest) PackageName() string {
	if b.Category == "" {
		return b.Name
	}
	return b.Category + "/" + b.Name
}

func (b *BoundManifest) Atom() string {
	return fmt.Sprintf("%s(==%s)", b.PackageName(), b.Version)
}

func (b *BoundManifest) Slug() string {
	if b.Metadata == nil {
		return ""
	}
	if slug, ok := b.Metadata["slug"].(string); ok {
		return slug
	}
	return ""
}

func (b *BoundManifest) IsPrerelease() bool {
	return IsPrereleaseVersion(b.Version)
}

// LoadManifests scans the packages directory used by current packages-index.
func LoadManifests(repoRoot string) ([]*BoundManifest, error) {
	packagesDir := filepath.Join(repoRoot, "packages")
	out, err := loadManifestsFrom(packagesDir)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}

	// Older experiments used manifests/; keep this as a harmless fallback for
	// local test repositories.
	return loadManifestsFrom(filepath.Join(repoRoot, "manifests"))
}

func loadManifestsFrom(root string) ([]*BoundManifest, error) {
	catEntries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*BoundManifest
	for _, catEnt := range catEntries {
		if !catEnt.IsDir() {
			continue
		}
		category := catEnt.Name()
		catDir := filepath.Join(root, category)
		pkgEntries, _ := os.ReadDir(catDir)
		for _, pkgEnt := range pkgEntries {
			if !pkgEnt.IsDir() {
				continue
			}
			pkgName := pkgEnt.Name()
			pkgDir := filepath.Join(catDir, pkgName)
			verEntries, _ := os.ReadDir(pkgDir)
			for _, verEnt := range verEntries {
				if verEnt.IsDir() {
					continue
				}
				name := verEnt.Name()
				if len(name) < 5 || name[len(name)-5:] != ".toml" {
					continue
				}
				version := name[:len(name)-5]
				path := filepath.Join(pkgDir, name)
				data, err := os.ReadFile(path)
				if err != nil {
					continue
				}
				var m Manifest
				if err := toml.Unmarshal(data, &m); err != nil {
					continue
				}
				out = append(out, &BoundManifest{
					Category: category,
					Name:     pkgName,
					Version:  version,
					Manifest: &m,
				})
			}
		}
	}
	return out, nil
}

// FindManifestByAtom finds the latest manifest matching atom.
func FindManifestByAtom(manifests []*BoundManifest, atom string) *BoundManifest {
	matches, err := FindManifestsByAtom(manifests, atom)
	if err != nil || len(matches) == 0 {
		return nil
	}
	return matches[0]
}

func FindManifestsByAtom(manifests []*BoundManifest, atom string) ([]*BoundManifest, error) {
	parsed, err := ParseAtom(atom)
	if err != nil {
		return nil, err
	}
	var out []*BoundManifest
	for _, m := range manifests {
		if parsed.Matches(m) {
			out = append(out, m)
		}
	}
	SortManifestsByVersion(out)
	return out, nil
}

func ResolvePackageAtoms(manifests []*BoundManifest, atoms []string) ([]*BoundManifest, error) {
	out := make([]*BoundManifest, 0, len(atoms))
	for _, atom := range atoms {
		m := FindManifestByAtom(manifests, atom)
		if m == nil {
			return nil, fmt.Errorf("atom %q matches no package in the repository", atom)
		}
		out = append(out, m)
	}
	return out, nil
}

func SortManifestsByVersion(manifests []*BoundManifest) {
	sort.SliceStable(manifests, func(i, j int) bool {
		cmp := CompareVersions(manifests[i].Version, manifests[j].Version)
		if cmp != 0 {
			return cmp > 0
		}
		return strings.Compare(manifests[i].PackageName(), manifests[j].PackageName()) < 0
	})
}
