package provision

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadManifestsReadsPackagesDir(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "packages", "board-image", "demo")
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `format = "v1"

[metadata]
desc = "demo"

[[distfiles]]
name = "demo.img"
size = 1
[distfiles.checksums]
sha256 = "00"

[blob]
distfiles = ["demo.img"]

[provisionable]
strategy = "dd-v1"
[provisionable.partition_map]
disk = "demo.img"
`
	if err := os.WriteFile(filepath.Join(pkgDir, "1.2.3.toml"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}

	manifests, err := LoadManifests(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) != 1 {
		t.Fatalf("got %d manifests, want 1", len(manifests))
	}
	if got := manifests[0].Atom(); got != "board-image/demo(==1.2.3)" {
		t.Fatalf("got atom %q", got)
	}
}

func TestFindManifestsByAtomSortsVersions(t *testing.T) {
	manifests := []*BoundManifest{
		{Category: "board-image", Name: "demo", Version: "1.0.0-rc.1", Manifest: &Manifest{}},
		{Category: "board-image", Name: "demo", Version: "1.0.0", Manifest: &Manifest{}},
		{Category: "board-image", Name: "demo", Version: "1.1.0", Manifest: &Manifest{}},
	}

	matches, err := FindManifestsByAtom(manifests, "board-image/demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 3 {
		t.Fatalf("got %d matches, want 3", len(matches))
	}
	if got := matches[0].Version; got != "1.1.0" {
		t.Fatalf("got first version %q", got)
	}
	if got := matches[2].Version; got != "1.0.0-rc.1" {
		t.Fatalf("got last version %q", got)
	}
}

func TestFindManifestsByAtomHonorsConstraints(t *testing.T) {
	manifests := []*BoundManifest{
		{Category: "board-image", Name: "demo", Version: "1.0.0", Manifest: &Manifest{}},
		{Category: "board-image", Name: "demo", Version: "2.0.0", Manifest: &Manifest{}},
	}

	matches, err := FindManifestsByAtom(manifests, "board-image/demo(<2.0.0)")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Version != "1.0.0" {
		t.Fatalf("unexpected matches: %#v", matches)
	}
}
