package provision

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// Device represents a removable storage device (SD card, USB drive, etc.)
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
		return fmt.Sprintf(`\\.\PhysicalDrive%d`, d.DiskNumber)
	}
	return fmt.Sprintf("/dev/sd%c", 'a'+d.DiskNumber)
}

// DisplayName returns a human-readable device name
func (d *Device) DisplayName() string {
	var parts []string
	if d.Model != "" {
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

// ListStorageDevices detects and returns all removable storage devices
func ListStorageDevices() ([]Device, error) {
	if runtime.GOOS == "windows" {
		return listStorageDevicesWindows()
	}
	return listStorageDevicesUnix()
}

// listStorageDevicesWindows uses PowerShell to detect removable devices on Windows
func listStorageDevicesWindows() ([]Device, error) {
	// Inline PowerShell script for device detection
	psScript := `
	$maxSDSizeGB = 128
	$sdKeywords = @('SD', 'Card', 'Reader', 'MMC', 'USB', 'Flash')

	function Get-DiskVolumeInfo {
		param([int]$DiskIndex)
		$partitions = Get-WmiObject Win32_DiskPartition | Where-Object { $_.DiskIndex -eq $DiskIndex }
		if (-not $partitions) { return $null }
		$logicalDisks = $partitions | ForEach-Object {
			Get-WmiObject Win32_LogicalDisk | Where-Object { $_.VolumeSerialNumber -eq $_.VolumeSerialNumber }
		}
		return $logicalDisks | Select-Object -First 1
	}

	function Format-FileSize {
		param([long]$SizeBytes)
		$sizeInGB = [math]::Round($SizeBytes / 1GB, 1)
		return "$sizeInGB GB"
	}

	$disks = Get-WmiObject Win32_DiskDrive | Where-Object {
		$_.MediaType -like "*Removable*" -or
		$_.MediaType -like "*SD*" -or
		$_.MediaType -like "*USB*" -or
		$_.Size -lt ($maxSDSizeGB * 1GB)
	}

	$results = @()
	foreach ($disk in $disks) {
		$volumeInfo = Get-DiskVolumeInfo -DiskIndex $disk.Index

		# Check if this looks like an SD card
		$isSD = $false
		foreach ($kw in $sdKeywords) {
			if ($disk.Model -match $kw) { $isSD = $true; break }
		}
		if ($disk.MediaType -match "Removable") { $isSD = $true }

		$device = @{
			device_id    = $disk.Index
			disk_number  = $disk.Index
			size         = [math]::Round($disk.Size / 1GB, 2)
			size_gb      = Format-FileSize -SizeBytes $disk.Size
			model        = $disk.Model
			media_type   = $disk.MediaType
			drive_letter = if ($volumeInfo) { $volumeInfo.DeviceID } else { "" }
			volume_name  = if ($volumeInfo) { $volumeInfo.VolumeName } else { "" }
			file_system  = if ($volumeInfo) { $volumeInfo.FileSystem } else { "" }
			is_sd_card   = $isSD
		}
		$results += $device
	}

	$results | ConvertTo-Json -Depth 3
	`

	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to execute PowerShell: %w", err)
	}

	var devices []Device
	if err := json.Unmarshal(output, &devices); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return devices, nil
}

// listStorageDevicesUnix uses lsblk to detect removable devices on Unix/Linux
func 	listStorageDevicesUnix() ([]Device, error) {
	// Try lsblk for basic device detection
	cmd := exec.Command("lsblk", "-d", "-n", "-o", "NAME,SIZE,MODEL,TYPE,MOUNTPOINT")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to execute lsblk: %w", err)
	}

	// Parse lsblk output (simplified)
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

		// Basic device info from lsblk
		dev := Device{
			DeviceID:   i,
			DiskNumber: i,
			Model:      "Unknown",
			SizeGB:     parts[1],
		}

		if len(parts) > 2 {
			dev.Model = parts[2]
		}

		devices = append(devices, dev)
	}

	return devices, nil
}
