package ui

import "ruyi-gui-provision/provision"

// WizardState holds shared state across wizard steps.
type WizardState struct {
	// Step1: device/variant/combo selection
	DeviceID  string
	VariantID string
	ComboID   string

	// Display names for preview
	DeviceName  string
	VariantName string
	ComboName   string

	// Step2: block device path (e.g. /dev/sdb)
	// For dd strategy, typically maps "disk" -> path
	BlockDevicePath string

	// Provision entities (loaded from repo)
	Entities  map[string]map[string]*provision.Entity
	Manifests []*provision.BoundManifest

	// Concrete package atoms selected by the GUI, including exact versions.
	SelectedPackageAtoms []string

	// Partition kinds that need block devices (from strategy, filled after combo selected)
	PartitionKinds []string
}

func NewWizardState() *WizardState {
	return &WizardState{}
}
