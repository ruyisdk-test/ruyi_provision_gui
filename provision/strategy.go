package provision

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sort"

	"go.starlark.net/starlark"
)

// PartitionMapDecl is partition kind -> path.
type PartitionMapDecl map[string]string

// StrategyDecl is §7.4 PackageProvisionStrategyDecl.
type StrategyDecl struct {
	Priority       int      `json:"priority" toml:"priority"`
	NeedCmd        []string `json:"need_cmd" toml:"need_cmd"`
	runtime        *StarlarkRuntime
	needHostFn     starlark.Callable
	pretendFn      starlark.Callable
	flashFn        starlark.Callable
}

// Strategies is name -> decl.
type Strategies map[string]*StrategyDecl

// LoadStrategies loads strategy declarations.
func LoadStrategies(repoRoot string) (Strategies, error) {
	out := defaultStrategies()
	runtime := NewStarlarkRuntime(repoRoot)
	loaded, err := runtime.LoadStrategies()
	if err != nil {
		log.Printf("failed to load Starlark provision strategies: %v", err)
		return out, nil
	}
	for name, decl := range loaded {
		out[name] = decl
	}
	return out, nil
}

func defaultStrategies() Strategies {
	return Strategies{
		"dd-v1": {
			Priority: 0,
			NeedCmd:  []string{"dd"},
		},
		"fastboot-v1": {
			Priority: 10,
			NeedCmd:  []string{"fastboot"},
		},
	}
}

func (s Strategies) GetStrategy(name string) *StrategyDecl {
	return s[name]
}

func (d *StrategyDecl) usesFastboot() bool {
	for _, cmd := range d.NeedCmd {
		if cmd == "fastboot" {
			return true
		}
	}
	return false
}

// Pretend generates human-readable step descriptions.
func (d *StrategyDecl) Pretend(imgPaths, blkdevPaths PartitionMapDecl) []string {
	if d == nil {
		return nil
	}
	if d.pretendFn != nil && d.runtime != nil {
		steps, err := d.runtime.CallStringList(d.pretendFn, imgPaths, blkdevPaths)
		if err == nil {
			return steps
		}
		log.Printf("Starlark pretend failed, using fallback: %v", err)
	}
	var lines []string
	for part, img := range imgPaths {
		if d.usesFastboot() {
			lines = append(lines, fmt.Sprintf("fastboot flash %s %s", part, img))
		} else {
			blk := blkdevPaths[part]
			if blk == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("dd if=%s of=%s bs=4M status=progress", img, blk))
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i] < lines[j] })
	return lines
}

// Flash runs dd or fastboot.
func (d *StrategyDecl) Flash(imgPaths, blkdevPaths PartitionMapDecl) (int, error) {
	return d_flash(d, imgPaths, blkdevPaths, nil, nil)
}

// FlashWithProgress runs dd or fastboot with progress callbacks.
func (d *StrategyDecl) FlashWithProgress(imgPaths, blkdevPaths PartitionMapDecl,
	onProgress func(current, total int64), onStatus func(string)) (int, error) {
	return d_flash(d, imgPaths, blkdevPaths, onProgress, onStatus)
}

// d_flash is the internal implementation of flash.
func d_flash(d *StrategyDecl, imgPaths, blkdevPaths PartitionMapDecl,
	onProgress func(current, total int64), onStatus func(string)) (int, error) {
	if d == nil {
		return 1, fmt.Errorf("no strategy")
	}
	if d.flashFn != nil && d.runtime != nil {
		if onStatus != nil {
			onStatus("Running provision strategy...")
		}
		return d.runtime.CallInt(d.flashFn, imgPaths, blkdevPaths)
	}

	for part, img := range imgPaths {
		// Handle fastboot strategy
		if d.usesFastboot() {
			if runtime.GOOS == "windows" {
				return 1, fmt.Errorf("fastboot is not supported on Windows")
			}
			if onStatus != nil {
				onStatus(fmt.Sprintf("Flashing %s with fastboot...", part))
			}
			cmd := exec.Command("fastboot", "flash", part, img)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			err := cmd.Run()
			if err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					return exit.ExitCode(), err
				}
				return 1, err
			}
			continue
		}

		// Handle dd strategy
		blk := blkdevPaths[part]
		if blk == "" {
			return 1, fmt.Errorf("missing block device for %s", part)
		}
		if runtime.GOOS == "windows" {
			// Use built-in Windows writer
			if onStatus != nil {
				onStatus(fmt.Sprintf("Writing %s to %s...", img, blk))
			}
			writer := NewWriter(img, blk, DefaultBlockSize)
			writer.OnProgress = onProgress
			writer.OnStatus = onStatus
			_, err := writer.WriteWithStats()
			if err != nil {
				return 1, fmt.Errorf("failed to write image: %w", err)
			}
		} else {
			// Use system dd command on Unix
			if onStatus != nil {
				onStatus(fmt.Sprintf("Writing %s to %s using dd...", img, blk))
			}
			cmd := exec.Command("dd", "if="+img, "of="+blk, "bs=4M", "status=progress")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			err := cmd.Run()
			if err != nil {
				if exit, ok := err.(*exec.ExitError); ok {
					return exit.ExitCode(), err
				}
				return 1, err
			}
		}
	}
	return 0, nil
}

// NeedHostBlkdevs returns partition kinds that need user-provided block devices.
func (d *StrategyDecl) NeedHostBlkdevs(parts []string) []string {
	if d == nil {
		return nil
	}
	if d.needHostFn != nil && d.runtime != nil {
		out, err := d.runtime.CallStringList(d.needHostFn, parts)
		if err == nil {
			return out
		}
		log.Printf("Starlark need_host_blkdevs failed, using fallback: %v", err)
	}
	if d.usesFastboot() {
		return nil
	}
	return parts
}
