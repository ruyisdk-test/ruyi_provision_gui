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

// Pretend generates human-readable step descriptions.
func (d *StrategyDecl) Pretend(imgPaths, blkdevPaths PartitionMapDecl) []string {
	if d == nil {
		return nil
	}
	var lines []string
	for part, img := range imgPaths {
		blk := blkdevPaths[part]
		if blk == "" {
			continue
		}
		if len(d.NeedCmd) > 0 && d.NeedCmd[0] == "fastboot" {
			lines = append(lines, fmt.Sprintf("fastboot flash %s %s", part, img))
		} else {
			lines = append(lines, fmt.Sprintf("dd if=%s of=%s bs=4M status=progress", img, blk))
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i] < lines[j] })
	return lines
}

// Flash runs dd or fastboot.
func (d *StrategyDecl) Flash(imgPaths, blkdevPaths PartitionMapDecl) (int, error) {
	if d == nil {
		return 1, fmt.Errorf("no strategy")
	}

	// Windows doesn't support direct dd/fastboot flashing
	if runtime.GOOS == "windows" {
		return 1, fmt.Errorf("direct flashing is not supported on Windows. Please enable 'Skip actual flashing' in settings and use a tool like Rufus or balenaEtcher to write the image to the disk manually")
	}

	for part, img := range imgPaths {
		blk := blkdevPaths[part]
		if blk == "" {
			continue
		}
		var cmd *exec.Cmd
		if len(d.NeedCmd) > 0 && d.NeedCmd[0] == "fastboot" {
			cmd = exec.Command("fastboot", "flash", part, img)
		} else {
			cmd = exec.Command("dd", "if="+img, "of="+blk, "bs=4M", "status=progress")
		}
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
	return 0, nil
}

// NeedHostBlkdevs returns partition kinds that need user-provided block devices.
func (d *StrategyDecl) NeedHostBlkdevs(parts []string) []string {
	if d == nil {
		return nil
	}
	if len(d.NeedCmd) > 0 && d.NeedCmd[0] == "fastboot" {
		return nil
	}
	return parts
}
