package provision

import (
	"fmt"
	"runtime"
)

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
		return "Select the target storage device (SD card, USB drive) for flashing."
	}
	return "Enter target block device path (e.g. /dev/sdb). Warning: flashing will overwrite all data on the device!"
}

// ValidateDevicePath validates a device path based on the platform
func ValidateDevicePath(path string) error {
	if runtime.GOOS == "windows" {
		// Windows: \\.\PhysicalDriveX
		if len(path) < 7 || path[:4] != "\\\\.\\" {
			return fmt.Errorf("invalid Windows device path format, expected \\\\.\\PhysicalDriveX")
		}
		for i := 4; i < len(path); i++ {
			if path[i] < '0' || path[i] > '9' {
				return fmt.Errorf("invalid Windows device path format")
			}
		}
		return nil
	}
	// Unix: /dev/sdX or /dev/nvmeXnY
	if len(path) < 6 || path[:5] != "/dev/" {
		return fmt.Errorf("path should be like /dev/sdX or /dev/nvmeXnY")
	}
	return nil
}
