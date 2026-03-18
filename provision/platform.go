package provision

import (
	"fmt"
	"runtime"
	"strings"
)

// ListBlockDevices lists block devices based on the platform
func ListBlockDevices() []string {
	if runtime.GOOS == "windows" {
		return ListBlockDevicesWindows()
	}
	return ListBlockDevicesUnix()
}

// IsWindowsDevicePath checks if a path is a Windows device path
func IsWindowsDevicePath(path string) bool {
	return strings.Contains(path, `\\.\PhysicalDrive`)
}

// IsUnixDevicePath checks if a path is a Unix/Linux device path
func IsUnixDevicePath(path string) bool {
	return strings.HasPrefix(path, "/dev/")
}

// ValidateDevicePath validates a device path based on the platform
func ValidateDevicePath(path string) error {
	if runtime.GOOS == "windows" {
		return ValidateWindowsDevicePath(path)
	}
	// Unix validation
	if len(path) < 6 || path[:5] != "/dev/" {
		return fmt.Errorf("path should be like /dev/sdX or /dev/nvmeXnY")
	}
	return nil
}

// GetDevicePlaceholder returns the appropriate placeholder text for device input
func GetDevicePlaceholder() string {
	if runtime.GOOS == "windows" {
		return `\\.\PhysicalDriveX (e.g., \\.\PhysicalDrive1)`
	}
	return "/dev/sdX or /dev/nvmeXnY"
}

// GetDeviceDescription returns the appropriate description text for device input
func GetDeviceDescription() string {
	if runtime.GOOS == "windows" {
		return "Enter target disk number (e.g., \\\\.\\PhysicalDrive1). WARNING: This will overwrite all data on the disk!"
	}
	return "Enter target block device path (e.g., /dev/sdb). Warning: flashing will overwrite all data on the device!"
}

// GetDetectDeviceButtonText returns the appropriate button text for device detection
func GetDetectDeviceButtonText() string {
	if runtime.GOOS == "windows" {
		return "Detect physical disks"
	}
	return "Detect block devices"
}

// GetFlashRequirementText returns the appropriate text about flash requirements
func GetFlashRequirementText() string {
	if runtime.GOOS == "windows" {
		return "Note: Flashing requires Administrator privileges."
	}
	return "Flashing requires root or sudo."
}

// SupportsDirectFlashing returns true if the platform supports direct flashing
func SupportsDirectFlashing() bool {
	if runtime.GOOS == "windows" {
		// Windows requires third-party tools like Rufus, or WSL
		// For now, we'll return false and recommend skip-flash mode
		return false
	}
	return true
}
