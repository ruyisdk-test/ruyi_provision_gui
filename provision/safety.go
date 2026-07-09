package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type mountInfo struct {
	Source string
	Target string
}

// ValidateFlashTargets rejects unsafe host block-device targets before writing.
func ValidateFlashTargets(paths PartitionMapDecl, requiredParts []string) error {
	if len(requiredParts) == 0 {
		return nil
	}
	if paths == nil {
		return fmt.Errorf("missing target block device mappings")
	}

	seen := map[string]string{}
	for _, part := range requiredParts {
		path := strings.TrimSpace(paths[part])
		if path == "" {
			return fmt.Errorf("missing target block device for %s", part)
		}
		if prevPart, ok := seen[path]; ok {
			return fmt.Errorf("target path %q is assigned to both %s and %s", path, prevPart, part)
		}
		seen[path] = part
	}

	mounts, err := currentMounts()
	if err != nil {
		return err
	}
	for path, part := range seen {
		if err := ValidateDevicePath(path); err != nil {
			return fmt.Errorf("target %s %q: %w", part, path, err)
		}
		if runtime.GOOS != "windows" {
			if err := validateUnixFlashTarget(path, mounts); err != nil {
				return fmt.Errorf("target %s %q: %w", part, path, err)
			}
		}
	}
	return nil
}

func currentMounts() ([]mountInfo, error) {
	if runtime.GOOS == "windows" {
		return nil, nil
	}
	data, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read mount table: %w", err)
	}
	return parseMounts(string(data)), nil
}

func parseMounts(contents string) []mountInfo {
	var mounts []mountInfo
	for _, line := range strings.Split(contents, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mounts = append(mounts, mountInfo{
			Source: unescapeMountField(fields[0]),
			Target: unescapeMountField(fields[1]),
		})
	}
	return mounts
}

func unescapeMountField(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOctalDigit(s[i+1]) && isOctalDigit(s[i+2]) && isOctalDigit(s[i+3]) {
			b.WriteByte((s[i+1]-'0')*64 + (s[i+2]-'0')*8 + (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func validateUnixFlashTarget(path string, mounts []mountInfo) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("inspect target: %w", err)
	}
	if info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		return fmt.Errorf("not a block device")
	}

	target := canonicalDevicePath(path)
	for _, mount := range mounts {
		if !strings.HasPrefix(mount.Source, "/dev/") {
			continue
		}
		source := canonicalDevicePath(mount.Source)
		if devicePathsConflict(target, source) {
			return fmt.Errorf("conflicts with mounted device %q at %q", mount.Source, mount.Target)
		}
	}
	return nil
}

func canonicalDevicePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(path)
}

func devicePathsConflict(target, mounted string) bool {
	target = filepath.Clean(target)
	mounted = filepath.Clean(mounted)
	if target == mounted {
		return true
	}
	if parent, ok := parentDiskPath(mounted); ok && parent == target {
		return true
	}
	if parent, ok := parentDiskPath(target); ok && parent == mounted {
		return true
	}
	return false
}

func parentDiskPath(path string) (string, bool) {
	dir, base := filepath.Split(filepath.Clean(path))
	if parent, ok := pStyleParent(base); ok {
		return filepath.Join(dir, parent), true
	}
	if parent, ok := suffixNumberParent(base); ok {
		return filepath.Join(dir, parent), true
	}
	return "", false
}

func pStyleParent(base string) (string, bool) {
	if !strings.HasPrefix(base, "nvme") && !strings.HasPrefix(base, "mmcblk") && !strings.HasPrefix(base, "loop") {
		return "", false
	}
	idx := strings.LastIndexByte(base, 'p')
	if idx <= 0 || idx == len(base)-1 {
		return "", false
	}
	if allDigits(base[idx+1:]) {
		return base[:idx], true
	}
	return "", false
}

func suffixNumberParent(base string) (string, bool) {
	prefixes := []string{"sd", "vd", "xvd", "hd"}
	matched := false
	for _, prefix := range prefixes {
		if strings.HasPrefix(base, prefix) {
			matched = true
			break
		}
	}
	if !matched {
		return "", false
	}

	idx := len(base)
	for idx > 0 && base[idx-1] >= '0' && base[idx-1] <= '9' {
		idx--
	}
	if idx == len(base) || idx == 0 {
		return "", false
	}
	return base[:idx], true
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isOctalDigit(c byte) bool {
	return c >= '0' && c <= '7'
}

func sortedRequiredParts(required map[string]bool) []string {
	parts := make([]string, 0, len(required))
	for part := range required {
		parts = append(parts, part)
	}
	sort.Strings(parts)
	return parts
}
