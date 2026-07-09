package provision

import (
	"runtime"
	"strings"
	"testing"
)

func TestValidateFlashTargetsRequiresMappings(t *testing.T) {
	err := ValidateFlashTargets(nil, []string{"disk"})
	if err == nil || !strings.Contains(err.Error(), "missing target block device mappings") {
		t.Fatalf("ValidateFlashTargets() error = %v, want missing mappings", err)
	}
}

func TestValidateFlashTargetsRejectsDuplicatePaths(t *testing.T) {
	err := ValidateFlashTargets(PartitionMapDecl{"boot": "/dev/sdb1", "root": "/dev/sdb1"}, []string{"boot", "root"})
	if err == nil || !strings.Contains(err.Error(), "assigned to both") {
		t.Fatalf("ValidateFlashTargets() error = %v, want duplicate path", err)
	}
}

func TestValidateFlashTargetsRejectsCharacterDevice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix block-device validation")
	}
	err := ValidateFlashTargets(PartitionMapDecl{"disk": "/dev/null"}, []string{"disk"})
	if err == nil || !strings.Contains(err.Error(), "not a block device") {
		t.Fatalf("ValidateFlashTargets() error = %v, want not a block device", err)
	}
}

func TestParseMountsUnescapesOctalFields(t *testing.T) {
	mounts := parseMounts(`/dev/sdb1 /media/Ruyi\040Disk ext4 rw 0 0`)
	if len(mounts) != 1 {
		t.Fatalf("parseMounts() len = %d, want 1", len(mounts))
	}
	if mounts[0].Source != "/dev/sdb1" || mounts[0].Target != "/media/Ruyi Disk" {
		t.Fatalf("parseMounts() = %+v", mounts[0])
	}
}

func TestDevicePathsConflict(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		mounted string
		want    bool
	}{
		{name: "same path", target: "/dev/sdb1", mounted: "/dev/sdb1", want: true},
		{name: "sd whole disk child mounted", target: "/dev/sdb", mounted: "/dev/sdb1", want: true},
		{name: "nvme whole disk child mounted", target: "/dev/nvme0n1", mounted: "/dev/nvme0n1p2", want: true},
		{name: "mmc whole disk child mounted", target: "/dev/mmcblk0", mounted: "/dev/mmcblk0p1", want: true},
		{name: "mounted whole disk target partition", target: "/dev/sdb1", mounted: "/dev/sdb", want: true},
		{name: "sibling partitions", target: "/dev/sdb1", mounted: "/dev/sdb2", want: false},
		{name: "different disks", target: "/dev/sdb", mounted: "/dev/sdc1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := devicePathsConflict(tt.target, tt.mounted); got != tt.want {
				t.Fatalf("devicePathsConflict(%q, %q) = %v, want %v", tt.target, tt.mounted, got, tt.want)
			}
		})
	}
}
