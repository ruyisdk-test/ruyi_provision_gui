package provision

import (
	"fmt"
	"log"
	"sort"
)

// FlowOptions holds repo path, URLs, and flags.
type FlowOptions struct {
	RepoDir       string
	RepoURL       string
	RepoBranch    string
	CacheDir      string
	TelemetryURL  string
	SkipFlash     bool
	HostBlkdevMap map[string]string
	LangCode      string
	OnProgress    func(current, total int64)
	OnStatus      func(string)
}

// Selection holds the GUI-selected device, variant, and image-combo.
type Selection struct {
	DeviceID     string
	VariantID    string
	ComboID      string
	PackageAtoms []string
}

// RunFlowWithSelection executes the provision flow with pre-selected device, variant, combo.
// Used when GUI has already collected user choices.
func RunFlowWithSelection(opts *FlowOptions, sel *Selection) error {
	repoDir := opts.RepoDir
	repoURL := opts.RepoURL
	branch := opts.RepoBranch
	if branch == "" {
		branch = "main"
	}

	// §2 Ensure repo
	if repoURL != "" {
		_, err := EnsureRepo(repoDir, repoURL, branch)
		if err != nil {
			return fmt.Errorf("ensure repo: %w", err)
		}
		log.Println("§2 repo ready:", repoDir)
	}

	// §3 config.toml
	cfg, err := LoadConfig(repoDir)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	log.Println("§3 config loaded, mirrors:", len(cfg.Mirrors))

	// §5 entities
	entityTypes := []string{"device", "device-variant", "image-combo"}
	entities, err := LoadEntities(repoDir, entityTypes)
	if err != nil {
		return fmt.Errorf("load entities: %w", err)
	}
	BuildReverseRefs(entities)

	// §6 manifests
	manifests, err := LoadManifests(repoDir)
	if err != nil {
		return fmt.Errorf("load manifests: %w", err)
	}
	log.Printf("§6 manifests loaded: %d packages", len(manifests))

	// §7 strategies
	strategies, err := LoadStrategies(repoDir)
	if err != nil {
		return fmt.Errorf("load strategies: %w", err)
	}
	log.Printf("§7 strategies loaded: %d", len(strategies))

	if opts.CacheDir == "" {
		opts.CacheDir = opts.RepoDir
	}

	// Resolve selection to combo and package atoms
	combo := GetEntityByRef(entities, "image-combo:"+sel.ComboID)
	if combo == nil {
		return fmt.Errorf("image-combo %q not found", sel.ComboID)
	}
	pkgAtoms := sel.PackageAtoms
	if len(pkgAtoms) == 0 {
		pkgAtoms = combo.PackageAtoms()
	}
	if len(pkgAtoms) == 0 {
		return fmt.Errorf("image-combo %q has no package atoms", sel.ComboID)
	}

	// §8–§9: install each package
	var installedPkgs []*BoundManifest
	selectedPkgs, err := ResolvePackageAtoms(manifests, pkgAtoms)
	if err != nil {
		return err
	}
	for _, m := range selectedPkgs {
		if m.Provisionable == nil || m.Blob == nil {
			return fmt.Errorf("package %s is not a provisionable blob", m.Atom())
		}
		installRoot := GlobalBlobInstallRoot(opts.CacheDir, m.NameForInstallation())
		if err := InstallBlobPackage(cfg, m, opts.CacheDir, installRoot); err != nil {
			return fmt.Errorf("install %s: %w", m.NameForInstallation(), err)
		}
		installedPkgs = append(installedPkgs, m)
		log.Printf("§8–§9 installed: %s -> %s", m.NameForInstallation(), installRoot)
	}

	// Sort strategies by priority
	type pkgStrat struct {
		pkg *BoundManifest
		str *StrategyDecl
	}
	var pkgStrats []pkgStrat
	for _, m := range installedPkgs {
		str := strategies.GetStrategy(m.Provisionable.Strategy)
		if str == nil {
			return fmt.Errorf("strategy %q not found for %s", m.Provisionable.Strategy, m.Atom())
		}
		pkgStrats = append(pkgStrats, pkgStrat{m, str})
	}
	sort.Slice(pkgStrats, func(i, j int) bool {
		return pkgStrats[i].str.Priority > pkgStrats[j].str.Priority
	})

	// HostBlkdevMap should already be set by GUI (Step2)
	// If fastboot strategy, may be empty
	if opts.HostBlkdevMap == nil {
		opts.HostBlkdevMap = make(map[string]string)
	}

	// §11 pretend: show steps
	var allSteps []string
	for _, ps := range pkgStrats {
		installRoot := GlobalBlobInstallRoot(opts.CacheDir, ps.pkg.NameForInstallation())
		imgPaths := MakePkgPartMap(installRoot, ps.pkg.Provisionable.PartitionMap)
		steps := ps.str.Pretend(imgPaths, opts.HostBlkdevMap)
		allSteps = append(allSteps, steps...)
	}
	log.Println("§11 pretend steps:")
	for _, s := range allSteps {
		log.Println("  ", s)
	}

	// §12 flash
	proceedFlash := !opts.SkipFlash && len(pkgStrats) > 0
	if proceedFlash {
		requiredParts := map[string]bool{}
		for _, ps := range pkgStrats {
			installRoot := GlobalBlobInstallRoot(opts.CacheDir, ps.pkg.NameForInstallation())
			imgPaths := MakePkgPartMap(installRoot, ps.pkg.Provisionable.PartitionMap)
			var partList []string
			for part := range imgPaths {
				partList = append(partList, part)
			}
			sort.Strings(partList)
			for _, part := range ps.str.NeedHostBlkdevs(partList) {
				requiredParts[part] = true
			}
		}
		if err := ValidateFlashTargets(opts.HostBlkdevMap, sortedRequiredParts(requiredParts)); err != nil {
			return fmt.Errorf("pre-flash safety check: %w", err)
		}

		for _, ps := range pkgStrats {
			installRoot := GlobalBlobInstallRoot(opts.CacheDir, ps.pkg.NameForInstallation())
			imgPaths := MakePkgPartMap(installRoot, ps.pkg.Provisionable.PartitionMap)
			code, err := ps.str.FlashWithProgress(imgPaths, opts.HostBlkdevMap, opts.OnProgress, opts.OnStatus)
			if err != nil {
				return fmt.Errorf("§12 flash: %w", err)
			}
			if code != 0 {
				return fmt.Errorf("§12 flash exited with code %d", code)
			}
		}
		log.Println("§12 flash done")
	} else {
		log.Println("§12 flash skipped")
	}

	return nil
}

func GetPartitionKindsForAtoms(repoDir string, pkgAtoms []string) ([]string, error) {
	manifests, err := LoadManifests(repoDir)
	if err != nil {
		return nil, err
	}
	strategies, err := LoadStrategies(repoDir)
	if err != nil {
		return nil, err
	}
	return GetPartitionKindsForResolvedAtoms(manifests, strategies, pkgAtoms)
}

func GetPartitionKindsForResolvedAtoms(manifests []*BoundManifest, strategies Strategies, pkgAtoms []string) ([]string, error) {
	pkgs, err := ResolvePackageAtoms(manifests, pkgAtoms)
	if err != nil {
		return nil, err
	}
	allParts := make(map[string]bool)
	for _, m := range pkgs {
		if m == nil || m.Provisionable == nil {
			continue
		}
		for p := range m.Provisionable.PartitionMap {
			allParts[p] = true
		}
	}
	var partList []string
	for p := range allParts {
		partList = append(partList, p)
	}
	sort.Strings(partList)

	requested := make(map[string]bool)
	for _, m := range pkgs {
		if m == nil || m.Provisionable == nil {
			continue
		}
		str := strategies.GetStrategy(m.Provisionable.Strategy)
		if str == nil {
			return nil, fmt.Errorf("strategy %q not found for %s", m.Provisionable.Strategy, m.Atom())
		}
		for _, p := range str.NeedHostBlkdevs(partList) {
			requested[p] = true
		}
	}
	var out []string
	for p := range requested {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// LoadRepoData loads config, entities, manifests for GUI to use.
// Returns entities store for device/variant/combo selection.
func LoadRepoData(repoDir string) (map[string]map[string]*Entity, error) {
	entityTypes := []string{"device", "device-variant", "image-combo"}
	entities, err := LoadEntities(repoDir, entityTypes)
	if err != nil {
		return nil, err
	}
	BuildReverseRefs(entities)
	return entities, nil
}

// GetPartitionKindsForCombo returns partition kinds (e.g. "disk" or "boot","root") needed by the combo.
func GetPartitionKindsForCombo(repoDir, comboID string) ([]string, error) {
	entities, err := LoadRepoData(repoDir)
	if err != nil {
		return nil, err
	}
	combo := GetEntityByRef(entities, "image-combo:"+comboID)
	if combo == nil {
		return nil, nil
	}
	manifests, err := LoadManifests(repoDir)
	if err != nil {
		return nil, err
	}
	strategies, err := LoadStrategies(repoDir)
	if err != nil {
		return nil, err
	}
	return GetPartitionKindsForResolvedAtoms(manifests, strategies, combo.PackageAtoms())
}

// BuildHostBlkdevMap builds partition kind -> path from user's base path.
// For "disk" uses path as-is. For "boot"/"root" derives partition paths.
// Unix: /dev/sdb -> /dev/sdb1, /dev/sdb2; /dev/nvme0n1 -> /dev/nvme0n1p1, p2
// Windows: \\.\PhysicalDrive1 -> \\.\PhysicalDrive1-part1, -part2 (simplified)
func BuildHostBlkdevMap(basePath string, partitionKinds []string) map[string]string {
	out := make(map[string]string)
	if len(partitionKinds) == 0 {
		return out
	}
	if len(partitionKinds) == 1 && partitionKinds[0] == "disk" {
		out["disk"] = basePath
		return out
	}
	// Multiple partitions: derive partition paths
	// Unix: /dev/sdb -> /dev/sdb1, /dev/sdb2; /dev/nvme0n1 -> /dev/nvme0n1p1, p2
	// Windows: \\.\PhysicalDrive1 -> \\.\PhysicalDrive1-part1, -part2
	prefix := basePath
	suffix := ""
	// Check if it's an nvme device (Unix)
	if len(basePath) >= 9 && basePath[:5] == "/dev/" && basePath[5:9] == "nvme" {
		suffix = "p"
	}
	// Check if it's a Windows path (starts with \\.\)
	if len(basePath) >= 7 && basePath[:4] == "\\\\.\\" {
		suffix = "-part"
	}
	for i, kind := range partitionKinds {
		n := i + 1
		if suffix == "-part" {
			// Windows partition naming (simplified - actual Windows uses volume GUIDs)
			out[kind] = fmt.Sprintf("%s%s%d", prefix, suffix, n)
		} else if suffix == "p" {
			out[kind] = fmt.Sprintf("%s%s%d", prefix, suffix, n)
		} else {
			out[kind] = fmt.Sprintf("%s%d", prefix, n)
		}
	}
	return out
}
