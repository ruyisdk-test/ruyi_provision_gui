package provision

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// Manifest is §6: package manifest.
type Manifest struct {
	Format       string                 `toml:"format"`
	Kind         []string               `toml:"kind"`
	Metadata     map[string]interface{} `toml:"metadata"`
	Distfiles    []DistfileDecl         `toml:"distfiles"`
	Blob         *BlobDecl              `toml:"blob"`
	Provisionable *ProvisionableDecl    `toml:"provisionable"`
}

type DistfileDecl struct {
	Name      string            `toml:"name"`
	URLs      []string          `toml:"urls,omitempty"`
	Restrict  []string          `toml:"restrict,omitempty"`
	Size      int64             `toml:"size"`
	Checksums map[string]string `toml:"checksums"`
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
	return b.Category + "-" + b.Name + "-" + b.Version
}

// LoadManifests scans manifests directory.
func LoadManifests(repoRoot string) ([]*BoundManifest, error) {
	manifestsDir := filepath.Join(repoRoot, "manifests")
	catEntries, err := os.ReadDir(manifestsDir)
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
		catDir := filepath.Join(manifestsDir, category)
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

// FindManifestByAtom finds a manifest matching atom.
func FindManifestByAtom(manifests []*BoundManifest, atom string) *BoundManifest {
	for _, m := range manifests {
		slug := m.Category + "/" + m.Name
		if atom == slug {
			return m
		}
		if len(atom) > len(slug) && atom[:len(slug)] == slug && atom[len(slug)] == '(' {
			return m
		}
	}
	return nil
}
