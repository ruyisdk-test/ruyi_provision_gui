package provision

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// ListBlockDevicesWindows uses PowerShell to list physical disks on Windows
func ListBlockDevicesWindows() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	// Use PowerShell to get physical disk information
	psScript := `Get-CimInstance -ClassName Win32_DiskDrive | Select-Object Index, Size, Model | ForEach-Object { "$($_.Index)|$($_.Size)|$($_.Model)" }`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", psScript)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return nil
	}

	var devices []string
	lines := strings.Split(out.String(), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) >= 1 {
			if index, err := strconv.Atoi(parts[0]); err == nil {
				// Return Windows device path format: \\.\PhysicalDriveX
				devicePath := fmt.Sprintf(`\\.\PhysicalDrive%d`, index)
				if len(parts) >= 3 {
					// Add size and model info for better UX
					sizeGB := "?"
					if sizeBytes, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
						sizeGB = fmt.Sprintf("%.0fGB", float64(sizeBytes)/(1024*1024*1024))
					}
					model := strings.TrimSpace(parts[2])
					devices = append(devices, fmt.Sprintf("%s (%s - %s)", devicePath, sizeGB, model))
				} else {
					devices = append(devices, devicePath)
				}
			}
		}
	}
	return devices
}

// ParseWindowsDevicePath extracts the disk index from Windows device path
func ParseWindowsDevicePath(path string) (int, error) {
	// Match \\.\PhysicalDriveX pattern
	re := regexp.MustCompile(`\\\.\\PhysicalDrive(\d+)`)
	matches := re.FindStringSubmatch(path)
	if len(matches) < 2 {
		return 0, fmt.Errorf("invalid Windows device path: %s", path)
	}
	return strconv.Atoi(matches[1])
}

// ValidateWindowsDevicePath checks if the device path is valid on Windows
func ValidateWindowsDevicePath(path string) error {
	re := regexp.MustCompile(`^\\\.\\PhysicalDrive\d+$`)
	if !re.MatchString(path) {
		return fmt.Errorf("invalid Windows device path format, expected \\\\.\\PhysicalDriveX")
	}
	index, err := ParseWindowsDevicePath(path)
	if err != nil {
		return err
	}
	// Check if the disk exists by querying PowerShell
	psScript := fmt.Sprintf(`Get-CimInstance -ClassName Win32_DiskDrive -Filter "Index=%d"`, index)
	cmd := exec.Command("powershell", "-NoProfile", "-Command", psScript)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("disk %d not found", index)
	}
	return nil
}

// GetWindowsPartitionPath returns the partition path for a given disk index and partition number
func GetWindowsPartitionPath(diskIndex int, partitionNumber int) string {
	// On Windows, partitions are accessed via volume GUIDs
	// This is a simplified version - in reality you'd need to use the Win32 API
	// For now, return a placeholder
	return fmt.Sprintf(`\\.\PhysicalDrive%d-part%d`, diskIndex, partitionNumber)
}
