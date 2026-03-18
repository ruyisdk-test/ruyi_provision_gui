package provision

import (
	"bytes"
	"os/exec"
	"runtime"
)

// ListBlockDevicesUnix uses lsblk to list block devices on Unix/Linux
func ListBlockDevicesUnix() []string {
	if runtime.GOOS == "windows" {
		return nil
	}
	// Try lsblk -d -n -o NAME to get disk names
	cmd := exec.Command("lsblk", "-d", "-n", "-o", "NAME", "-e", "7,11")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return nil
	}

	var devices []string
	seen := make(map[string]bool)
	for _, line := range splitLinesUnix(out.String()) {
		if len(line) > 0 {
			path := "/dev/" + line
			if !seen[path] {
				seen[path] = true
				devices = append(devices, path)
			}
		}
	}
	return devices
}

func splitLinesUnix(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '\n' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	return out
}
