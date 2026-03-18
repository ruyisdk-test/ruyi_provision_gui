# sd-detect.ps1
# SD Card Device Detection Module for ruyi-gui
# Version: 1.0

param(
    [Parameter(Mandatory = $false)]
    [switch]$AsJson
)

#region Constants

$script:MAX_SD_CARD_SIZE_GB = 128
$script:MIN_SD_INDICATORS = 2
$script:SD_KEYWORDS = @('SD', 'Card', 'Reader', 'MMC', 'USB', 'Flash')

#endregion

#region Private Helper Functions

function Get-DiskVolumeInfo {
    param(
        [Parameter(Mandatory = $true)]
        [int]$DiskIndex
    )

    $partitions = Get-WmiObject Win32_DiskPartition |
                  Where-Object { $_.DiskIndex -eq $DiskIndex }

    if (-not $partitions) {
        return $null
    }

    $logicalDisks = $partitions | ForEach-Object {
        Get-WmiObject Win32_LogicalDisk |
        Where-Object { $_.VolumeSerialNumber -eq $_.VolumeSerialNumber }
    }

    return $logicalDisks | Select-Object -First 1
}

function Format-FileSize {
    param([long]$SizeBytes)

    $sizeInGB = [math]::Round($SizeBytes / 1GB, 1)
    return "$sizeInGB GB"
}

function Test-SDKeyword {
    param([string]$Text)

    if ([string]::IsNullOrEmpty($Text)) {
        return $false
    }

    foreach ($keyword in $script:SD_KEYWORDS) {
        if ($Text -match $keyword) {
            return $true
        }
    }

    return $false
}

#endregion

#region Public Functions

function Test-IsSDCard {
    param(
        [Parameter(Mandatory = $true)]
        $Disk
    )

    $indicators = @(
        (Test-SDKeyword $Disk.Model),
        ($Disk.MediaType -match "Removable"),
        ($Disk.Size -lt ($script:MAX_SD_CARD_SIZE_GB * 1GB))
    )

    return ($indicators.Where({ $_ }).Count -ge $script:MIN_SD_INDICATORS)
}

function Get-PhysicalSD {
    [CmdletBinding()]
    [OutputType([PSCustomObject[]])]
    param()

    $disks = Get-WmiObject Win32_DiskDrive |
             Where-Object {
                 $_.MediaType -like "*Removable*" -or
                 $_.MediaType -like "*SD*" -or
                 $_.Size -lt ($script:MAX_SD_CARD_SIZE_GB * 1GB)
             }

    $results = [System.Collections.Generic.List[PSCustomObject]]::new()

    foreach ($disk in $disks) {
        $volumeInfo = Get-DiskVolumeInfo -DiskIndex $disk.Index

        $device = [PSCustomObject]@{
            DeviceID    = $disk.Index
            DiskNumber  = $disk.Index
            Size        = [math]::Round($disk.Size / 1GB, 2)
            SizeGB      = Format-FileSize -SizeBytes $disk.Size
            Model       = $disk.Model
            MediaType   = $disk.MediaType
            DriveLetter = if ($volumeInfo) { $volumeInfo.DeviceID } else { "" }
            VolumeName  = if ($volumeInfo) { $volumeInfo.VolumeName } else { "" }
            FileSystem  = if ($volumeInfo) { $volumeInfo.FileSystem } else { "" }
            IsSDCard    = Test-IsSDCard $disk
        }

        $results.Add($device)
    }

    return $results.ToArray()
}

#endregion

# Convert device object to snake_case for JSON marshaling
function ConvertTo-SnakeCaseObject {
    param([PSCustomObject]$InputObject)

    return [PSCustomObject]@{
        device_id    = $InputObject.DeviceID
        disk_number  = $InputObject.DiskNumber
        size         = $InputObject.Size
        size_gb      = $InputObject.SizeGB
        model        = $InputObject.Model
        media_type   = $InputObject.MediaType
        drive_letter = if ($InputObject.DriveLetter) { $InputObject.DriveLetter } else { "" }
        volume_name  = if ($InputObject.VolumeName) { $InputObject.VolumeName } else { "" }
        file_system  = if ($InputObject.FileSystem) { $InputObject.FileSystem } else { "" }
        is_sd_card   = $InputObject.IsSDCard
    }
}

# Main entry point
if ($AsJson) {
    $devices = Get-PhysicalSD
    if ($null -eq $devices -or $devices.Count -eq 0) {
        Write-Output "[]"
    } else {
        # Convert to snake_case objects
        $snakeDevices = $devices | ForEach-Object { ConvertTo-SnakeCaseObject -InputObject $_ }
        $json = $snakeDevices | ConvertTo-Json -Depth 3
        if ($json -notmatch '^\s*\[') {
            # Single object, wrap in array
            Write-Output "[$json]"
        } else {
            Write-Output $json
        }
    }
}
