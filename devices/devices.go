// Package devices provides SD card/USB device detection (migrated from sd_detect)
package devices

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Device represents an SD card or removable device
type Device struct {
	DeviceID    int     `json:"device_id"`
	DiskNumber  int     `json:"disk_number"`
	Size        float64 `json:"size"`
	SizeGB      string  `json:"size_gb"`
	Model       string  `json:"model"`
	MediaType   string  `json:"media_type"`
	DriveLetter string  `json:"drive_letter"`
	VolumeName  string  `json:"volume_name"`
	FileSystem  string  `json:"file_system"`
	IsSDCard    bool    `json:"is_sd_card"`
}

// DevicePath returns the platform-specific device path
func (d *Device) DevicePath() string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`\\\\.\PhysicalDrive%d`, d.DiskNumber)
	}
	return fmt.Sprintf("/dev/sd%c", 'a'+d.DiskNumber)
}

// DisplayName returns a human-readable device name
func (d *Device) DisplayName() string {
	var parts []string
	if d.Model != "" && d.Model != "Generic USB Device" {
		parts = append(parts, d.Model)
	}
	if d.SizeGB != "" {
		parts = append(parts, d.SizeGB)
	}
	if d.DriveLetter != "" {
		parts = append(parts, fmt.Sprintf("(%s)", d.DriveLetter))
	}
	result := strings.Join(parts, " - ")
	if result == "" {
		result = fmt.Sprintf("Disk %d", d.DiskNumber)
	}
	return result
}

// Detector handles device detection operations
type Detector struct {
	scriptPath string
}

// NewDetector creates a new device detector
func NewDetector() *Detector {
	// Try multiple paths to find the script
	candidates := []string{}

	// 1. Relative to current working directory
	if runtime.GOOS == "windows" {
		candidates = append(candidates, "scripts\\sd-detect.ps1")
	} else {
		candidates = append(candidates, "scripts/sd-detect.ps1")
	}

	// 2. Relative to executable directory
	exePath, _ := os.Executable()
	if exePath != "" {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates, filepath.Join(exeDir, "scripts", "sd-detect.ps1"))
	}

	// 3. Absolute path using current directory
	cwd, _ := os.Getwd()
	candidates = append(candidates, filepath.Join(cwd, "scripts", "sd-detect.ps1"))

	// Find the first existing script
	var scriptPath string
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			scriptPath = path
			break
		}
	}

	if scriptPath == "" {
		scriptPath = candidates[0] // Fallback to first candidate
	}

	return &Detector{
		scriptPath: scriptPath,
	}
}

// DetectDevices detects all removable SD card/USB devices by calling PowerShell
func (d *Detector) DetectDevices() ([]Device, error) {
	if runtime.GOOS != "windows" {
		return d.detectDevicesUnix()
	}

	// Build PowerShell command - call sd-detect.ps1 with -AsJson
	args := []string{
		"-NoProfile",
		"-ExecutionPolicy", "Bypass",
		"-File", d.scriptPath,
		"-AsJson",
	}

	cmd := exec.Command("powershell.exe", args...)

	// Execute command and capture output
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to execute PowerShell (script: %s): %w", d.scriptPath, err)
	}

	// Parse JSON output
	var devices []Device
	if err := json.Unmarshal(output, &devices); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w, output: %s", err, string(output))
	}

	return devices, nil
}

// detectDevicesUnix provides fallback for non-Windows platforms
func (d *Detector) detectDevicesUnix() ([]Device, error) {
	cmd := exec.Command("lsblk", "-d", "-n", "-o", "NAME,SIZE,MODEL,TYPE,MOUNTPOINT")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to execute lsblk: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	devices := make([]Device, 0)

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}

		// Skip non-removable devices
		if len(parts) > 3 && parts[3] != "rom" {
			continue
		}

		dev := Device{
			DeviceID:   i,
			DiskNumber: i,
			Model:      "Storage Device",
			SizeGB:     parts[1],
		}

		if len(parts) > 2 {
			dev.Model = parts[2]
		}

		devices = append(devices, dev)
	}

	return devices, nil
}

// DetectDevicesSync synchronously detects devices (convenience wrapper)
func DetectDevicesSync() ([]Device, error) {
	d := NewDetector()
	return d.DetectDevices()
}
