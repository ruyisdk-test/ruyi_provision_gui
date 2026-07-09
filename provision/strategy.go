package provision

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/pelletier/go-toml/v2"
)

// PartitionMapDecl is partition kind -> path.
type PartitionMapDecl map[string]string

// StrategyDecl is §7.4 PackageProvisionStrategyDecl.
type StrategyDecl struct {
	Priority int      `json:"priority" toml:"priority"`
	NeedCmd  []string `json:"need_cmd" toml:"need_cmd"`
}

// Strategies is name -> decl.
type Strategies map[string]*StrategyDecl

// LoadStrategies loads strategy declarations.
func LoadStrategies(repoRoot string) (Strategies, error) {
	pluginDir := filepath.Join(repoRoot, "plugins", "ruyi-device-provision-strategy-std")
	p := filepath.Join(pluginDir, "strategies.toml")
	data, err := os.ReadFile(p)
	if err != nil {
		return defaultStrategies(), nil
	}
	var raw map[string]interface{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return defaultStrategies(), nil
	}
	out := make(Strategies)
	for name, v := range raw {
		m, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		decl := &StrategyDecl{}
		if p, ok := m["priority"].(int64); ok {
			decl.Priority = int(p)
		}
		if cmd, ok := m["need_cmd"].([]interface{}); ok {
			for _, c := range cmd {
				if s, ok := c.(string); ok {
					decl.NeedCmd = append(decl.NeedCmd, s)
				}
			}
		}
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
	if d.usesFastboot() {
		return nil
	}
	return parts
}
