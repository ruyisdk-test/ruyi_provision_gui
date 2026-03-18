package ui

import (
	"fmt"
	"log"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"ruyi-gui-provision/devices"
	"ruyi-gui-provision/provision"
)

func descriptionLabel(text string) fyne.CanvasObject {
	rt := widget.NewRichText(
		&widget.TextSegment{
			Style: widget.RichTextStyle{
				ColorName: theme.ColorNameForeground,
				Inline:    false,
				SizeName:  theme.SizeNameCaptionText,
			},
			Text: text,
		},
	)
	rt.Wrapping = fyne.TextWrapWord
	return rt
}

func stepGap() fyne.CanvasObject {
	return widget.NewLabel("")
}

func getVariantDisplayName(dev, variant *provision.Entity) string {
	if name := variant.DisplayName(); name != "" {
		return name
	}
	variantName, _ := variant.Data[variant.Type].(map[string]interface{})["variant_name"].(string)
	return fmt.Sprintf("%s (%s)", dev.DisplayName(), variantName)
}

// Step1DeviceSelection Step 1: Device selection (loaded from provision entities)
type Step1DeviceSelection struct {
	deviceSelect  *widget.Select
	variantSelect *widget.Select
	comboSelect   *widget.Select
	refreshBtn    *widget.Button
	statusLabel   *widget.Label
	progressBar   *widget.ProgressBar
	wizard        *Wizard
	state         *WizardState
	isLoading     bool
}

func NewStep1DeviceSelection(wizard *Wizard, state *WizardState) *Step1DeviceSelection {
	s := &Step1DeviceSelection{
		wizard: wizard,
		state:  state,
	}
	s.initUI()
	s.loadData()
	return s
}

func (s *Step1DeviceSelection) initUI() {
	s.deviceSelect = widget.NewSelect([]string{}, func(selected string) {
		s.onDeviceSelected(selected)
	})
	s.deviceSelect.PlaceHolder = "Select device type"

	s.variantSelect = widget.NewSelect([]string{}, func(selected string) {
		s.onVariantSelected(selected)
	})
	s.variantSelect.PlaceHolder = "Select device variant"

	s.comboSelect = widget.NewSelect([]string{}, func(selected string) {
		s.onComboSelected(selected)
	})
	s.comboSelect.PlaceHolder = "Select system configuration"

	s.progressBar = widget.NewProgressBar()
	s.progressBar.Hide()

	s.refreshBtn = widget.NewButton("Refresh device list", func() {
		s.loadData()
	})

	s.statusLabel = widget.NewLabel("")
	s.statusLabel.Wrapping = fyne.TextWrapWord
}

func (s *Step1DeviceSelection) loadData() {
	if s.isLoading {
		return // Already loading
	}
	s.isLoading = true
	s.setLoading(true)

	// Initialize settings if not already done
	initSettings()

	repoDir := GlobalSettings.RepoDir
	if repoDir == "" {
		repoDir = DefaultRepoDir()
		GlobalSettings.RepoDir = repoDir
	}

	// Auto-clone repo if it doesn't exist
	repoURL := GlobalSettings.RepoURL
	if repoURL == "" {
		repoURL = DefaultRepoURL()
		GlobalSettings.RepoURL = repoURL
	}
	repoBranch := GlobalSettings.RepoBranch
	if repoBranch == "" {
		repoBranch = DefaultRepoBranch()
		GlobalSettings.RepoBranch = repoBranch
	}

	log.Printf("loadData: repoDir=%s, repoURL=%s, branch=%s", repoDir, repoURL, repoBranch)
	s.statusLabel.SetText("Checking repository: " + repoDir)

	// Try to load data first
	entities, err := provision.LoadRepoData(repoDir)
	log.Printf("loadData: LoadRepoData returned entities=%v, err=%v", entities != nil, err)

	if err != nil {
		// Error loading - try to clone
		log.Printf("loadData: Error loading repo, will clone: %v", err)
		s.statusLabel.SetText("Repository not found. Cloning from " + repoURL + "...")
		s.progressBar.Show()
		s.progressBar.SetValue(0)

		go s.cloneAndLoad(repoDir, repoURL, repoBranch)
		return
	}

	// Check if entities is empty (directory exists but no data)
	devices := provision.IterEntities(entities, []string{"device"})
	if len(devices) == 0 {
		log.Printf("loadData: No devices found, will clone")
		s.statusLabel.SetText("No devices found. Cloning from " + repoURL + "...")
		s.progressBar.Show()
		s.progressBar.SetValue(0)

		go s.cloneAndLoad(repoDir, repoURL, repoBranch)
		return
	}

	// Data loaded successfully
	log.Printf("loadData: Successfully loaded %d devices", len(devices))
	s.finishLoading(entities, repoDir)
}

func (s *Step1DeviceSelection) cloneAndLoad(repoDir, repoURL, repoBranch string) {
	defer func() {
		s.isLoading = false
		log.Printf("cloneAndLoad: Finished loading")
	}()

	log.Printf("cloneAndLoad: Starting clone from %s to %s", repoURL, repoDir)

	// Clone with progress - show progress indicator
	s.progressBar.Show()
	s.progressBar.SetValue(0)

	statusChan := make(chan string, 100) // Larger buffer

	// Start a goroutine to update UI from status messages
	// Note: Don't call Refresh() from goroutines - Fyne handles this internally
	go func() {
		for msg := range statusChan {
			log.Printf("cloneAndLoad: Status: %s", msg)
			// Strip ANSI escape codes that cause rendering issues
			cleanMsg := stripAnsiCodes(msg)
			// Just call SetText - it's goroutine-safe in Fyne
			s.statusLabel.SetText(cleanMsg)
		}
	}()

	err := provision.EnsureRepoWithProgress(repoDir, repoURL, repoBranch, statusChan)
	close(statusChan)

	log.Printf("cloneAndLoad: Clone completed, err=%v", err)

	if err != nil {
		log.Printf("cloneAndLoad: Clone failed: %v", err)
		errorMsg := "Failed to clone repository!\n\n" + err.Error() + "\n\nPlease check:\n1. Internet connection\n2. Try clicking 'Refresh device list' to retry"
		s.statusLabel.SetText(errorMsg)
		s.progressBar.Hide()
		s.setLoading(false)
		s.deviceSelect.SetOptions([]string{})
		s.variantSelect.SetOptions([]string{})
		s.comboSelect.SetOptions([]string{})
		return
	}

	// Try loading again after clone
	s.statusLabel.SetText("Clone completed. Loading devices...")
	entities, err := provision.LoadRepoData(repoDir)
	log.Printf("cloneAndLoad: LoadRepoData after clone: entities=%v, err=%v", entities != nil, err)

	if err != nil {
		s.statusLabel.SetText("Load failed: " + err.Error())
		s.progressBar.Hide()
		s.setLoading(false)
		s.deviceSelect.SetOptions([]string{})
		s.variantSelect.SetOptions([]string{})
		s.comboSelect.SetOptions([]string{})
		return
	}

	s.progressBar.SetValue(1)
	s.finishLoading(entities, repoDir)
}

// stripAnsiCodes removes ANSI escape codes from strings
func stripAnsiCodes(s string) string {
	// Simple regex-free approach to strip ANSI codes
	result := make([]rune, 0, len(s))
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			continue
		}
		if inEscape {
			if r >= 'A' && r <= 'z' { // End of escape sequence
				inEscape = false
			}
			continue
		}
		result = append(result, r)
	}
	return string(result)
}

func (s *Step1DeviceSelection) finishLoading(entities map[string]map[string]*provision.Entity, repoDir string) {
	s.state.Entities = entities
	s.progressBar.Hide()

	devices := provision.IterEntities(entities, []string{"device"})
	if len(devices) == 0 {
		s.statusLabel.SetText("No devices found in repo. Check repository path in settings.")
		s.setLoading(false)
		s.deviceSelect.SetOptions([]string{})
		s.variantSelect.SetOptions([]string{})
		s.comboSelect.SetOptions([]string{})
		return
	}

	// Build device options: displayName (id) - leave selection blank initially
	deviceOpts := make([]string, len(devices))
	for i, d := range devices {
		name := d.DisplayName()
		if name == "" {
			name = d.ID
		}
		deviceOpts[i] = fmt.Sprintf("%s (%s)", name, d.ID)
	}
	s.deviceSelect.SetOptions(deviceOpts)
	s.deviceSelect.ClearSelected()
	s.variantSelect.SetOptions([]string{})
	s.variantSelect.ClearSelected()
	s.comboSelect.SetOptions([]string{})
	s.comboSelect.ClearSelected()
	s.statusLabel.SetText(fmt.Sprintf("Loaded %d devices. Select device, variant, and configuration.", len(devices)))
	s.setLoading(false)
}

func (s *Step1DeviceSelection) setLoading(loading bool) {
	if loading {
		s.deviceSelect.Disable()
		s.variantSelect.Disable()
		s.comboSelect.Disable()
		s.refreshBtn.Disable()
	} else {
		s.deviceSelect.Enable()
		s.variantSelect.Enable()
		s.comboSelect.Enable()
		s.refreshBtn.Enable()
	}
	if s.wizard != nil {
		s.wizard.UpdateNextButton()
	}
}

func (s *Step1DeviceSelection) onDeviceSelected(opt string) {
	if s.state.Entities == nil || opt == "" {
		return
	}
	// Extract device ID from "displayName (id)"
	devID := extractIDFromOption(opt)
	if devID == "" {
		return
	}

	dev := provision.GetEntityByRef(s.state.Entities, "device:"+devID)
	if dev == nil {
		return
	}

	variants := provision.TraverseRelatedEntities(s.state.Entities, dev, true, false, []string{"device-variant"})
	variantOpts := make([]string, len(variants))
	for i, v := range variants {
		variantOpts[i] = fmt.Sprintf("%s (%s)", getVariantDisplayName(dev, v), v.ID)
	}
	s.variantSelect.SetOptions(variantOpts)
	s.variantSelect.ClearSelected()
	s.comboSelect.SetOptions([]string{})
	s.comboSelect.ClearSelected()

	if s.wizard != nil {
		s.wizard.UpdateNextButton()
	}
}

func (s *Step1DeviceSelection) onVariantSelected(opt string) {
	if s.state.Entities == nil || opt == "" {
		return
	}
	variantID := extractIDFromOption(opt)
	if variantID == "" {
		return
	}

	variant := provision.GetEntityByRef(s.state.Entities, "device-variant:"+variantID)
	if variant == nil {
		return
	}

	combos := provision.TraverseRelatedEntities(s.state.Entities, variant, false, true, []string{"image-combo"})
	comboOpts := make([]string, len(combos))
	for i, c := range combos {
		name := c.DisplayName()
		if name == "" {
			name = c.ID
		}
		comboOpts[i] = fmt.Sprintf("%s (%s)", name, c.ID)
	}
	s.comboSelect.SetOptions(comboOpts)
	s.comboSelect.ClearSelected()

	if s.wizard != nil {
		s.wizard.UpdateNextButton()
	}
}

func (s *Step1DeviceSelection) onComboSelected(opt string) {
	if opt != "" {
		s.state.ComboID = extractIDFromOption(opt)
		combo := provision.GetEntityByRef(s.state.Entities, "image-combo:"+s.state.ComboID)
		if combo != nil {
			s.state.ComboName = combo.DisplayName()
			if s.state.ComboName == "" {
				s.state.ComboName = s.state.ComboID
			}
		}
	}
	if s.wizard != nil {
		s.wizard.UpdateNextButton()
	}
}

func extractIDFromOption(opt string) string {
	for i := len(opt) - 1; i >= 0; i-- {
		if opt[i] == '(' {
			if i+1 < len(opt) && opt[len(opt)-1] == ')' {
				return opt[i+1 : len(opt)-1]
			}
			return ""
		}
	}
	return opt
}

func (s *Step1DeviceSelection) GetTitle() string {
	return "Device Selection"
}

func (s *Step1DeviceSelection) GetContent() fyne.CanvasObject {
	form := container.New(layout.NewFormLayout(),
		widget.NewLabel("Device type:"), s.deviceSelect,
		widget.NewLabel("Device variant:"), s.variantSelect,
		widget.NewLabel("System configuration:"), s.comboSelect,
	)
	return container.NewVBox(
		descriptionLabel("Select device type, variant, and system configuration. Data loaded from ruyi repo."),
		stepGap(),
		form,
		stepGap(),
		s.progressBar,
		s.statusLabel,
		s.refreshBtn,
	)
}

func (s *Step1DeviceSelection) CanNext() bool {
	return s.deviceSelect.Selected != "" &&
		s.variantSelect.Selected != "" &&
		s.comboSelect.Selected != ""
}

func (s *Step1DeviceSelection) OnNext() {
	// Save to state
	devOpt := s.deviceSelect.Selected
	varOpt := s.variantSelect.Selected
	s.state.DeviceID = extractIDFromOption(devOpt)
	s.state.VariantID = extractIDFromOption(varOpt)
	s.state.ComboID = extractIDFromOption(s.comboSelect.Selected)

	if dev := provision.GetEntityByRef(s.state.Entities, "device:"+s.state.DeviceID); dev != nil {
		s.state.DeviceName = dev.DisplayName()
		if s.state.DeviceName == "" {
			s.state.DeviceName = s.state.DeviceID
		}
	}
	if v := provision.GetEntityByRef(s.state.Entities, "device-variant:"+s.state.VariantID); v != nil {
		s.state.VariantName = getVariantDisplayName(
			provision.GetEntityByRef(s.state.Entities, "device:"+s.state.DeviceID),
			v,
		)
		if s.state.VariantName == "" {
			s.state.VariantName = s.state.VariantID
		}
	}
	if c := provision.GetEntityByRef(s.state.Entities, "image-combo:"+s.state.ComboID); c != nil {
		s.state.ComboName = c.DisplayName()
		if s.state.ComboName == "" {
			s.state.ComboName = s.state.ComboID
		}
	}
}

func (s *Step1DeviceSelection) OnBack() {}

func (s *Step1DeviceSelection) Validate() error {
	if s.deviceSelect.Selected == "" {
		return fmt.Errorf("please select a device type")
	}
	if s.variantSelect.Selected == "" {
		return fmt.Errorf("please select a device variant")
	}
	if s.comboSelect.Selected == "" {
		return fmt.Errorf("please select a system configuration")
	}
	return nil
}

// Step2StorageSelection Step 2: Storage device selection
type Step2StorageSelection struct {
	deviceSelect  *widget.Select
	pathEntry     *widget.Entry
	detectBtn     *widget.Button
	refreshBtn    *widget.Button
	statusLabel   *widget.Label
	wizard        *Wizard
	state         *WizardState
	detectedDevices []devices.Device
}

func NewStep2StorageSelection(wizard *Wizard, state *WizardState) *Step2StorageSelection {
	s := &Step2StorageSelection{
		wizard: wizard,
		state:  state,
	}
	s.initUI()
	return s
}

func (s *Step2StorageSelection) initUI() {
	s.deviceSelect = widget.NewSelect([]string{}, func(selected string) {
		s.onDeviceSelected(selected)
	})
	s.deviceSelect.PlaceHolder = "Select a storage device"

	s.pathEntry = widget.NewEntry()
	s.pathEntry.SetPlaceHolder(provision.GetDevicePlaceholder())
	s.pathEntry.OnChanged = func(_ string) {
		if s.wizard != nil {
			s.wizard.UpdateNextButton()
		}
	}

	s.detectBtn = widget.NewButton("Detect Storage Devices", func() {
		s.detectDevices()
	})

	s.refreshBtn = widget.NewButton("Refresh", func() {
		s.detectDevices()
	})

	s.statusLabel = widget.NewLabel(provision.GetDeviceDescription())
	s.statusLabel.Wrapping = fyne.TextWrapWord
}

func (s *Step2StorageSelection) detectDevices() {
	s.statusLabel.SetText("Detecting storage devices...")
	s.deviceSelect.SetOptions([]string{})
	s.deviceSelect.ClearSelected()
	s.detectedDevices = nil

	detector := devices.NewDetector()
	detectedDevices, err := detector.DetectDevices()
	if err != nil {
		s.statusLabel.SetText("Detection failed: " + err.Error())
		return
	}

	if len(detectedDevices) == 0 {
		s.statusLabel.SetText("No storage devices detected. Please insert an SD card or USB drive.")
		return
	}

	s.detectedDevices = detectedDevices
	opts := make([]string, len(detectedDevices))
	for i, dev := range detectedDevices {
		opts[i] = fmt.Sprintf("%s - %s", dev.DevicePath(), dev.DisplayName())
	}
	s.deviceSelect.SetOptions(opts)
	s.deviceSelect.SetSelected(opts[0])

	// Also populate the path entry
	if len(detectedDevices) > 0 {
		s.pathEntry.SetText(detectedDevices[0].DevicePath())
	}

	s.statusLabel.SetText(fmt.Sprintf("Detected %d device(s). Select target for flashing.", len(detectedDevices)))
}

func (s *Step2StorageSelection) onDeviceSelected(selected string) {
	if selected == "" {
		s.pathEntry.SetText("")
		return
	}

	// Extract device path from the selection (format: "path - display name")
	for i, c := range selected {
		if c == '-' {
			devicePath := strings.TrimSpace(selected[:i])
			s.pathEntry.SetText(devicePath)
			break
		}
	}

	if s.wizard != nil {
		s.wizard.UpdateNextButton()
	}
}

func (s *Step2StorageSelection) GetTitle() string {
	return "Storage Device Selection"
}

func (s *Step2StorageSelection) GetContent() fyne.CanvasObject {
	return container.NewVBox(
		descriptionLabel("Select the target storage device (SD card, USB drive) for flashing."),
		stepGap(),
		widget.NewLabel("Detected devices:"),
		s.deviceSelect,
		stepGap(),
		container.NewHBox(s.detectBtn, s.refreshBtn),
		stepGap(),
		widget.NewLabel("Or enter device path manually:"),
		s.pathEntry,
		stepGap(),
		s.statusLabel,
	)
}

func (s *Step2StorageSelection) CanNext() bool {
	return len(s.pathEntry.Text) > 0
}

func (s *Step2StorageSelection) OnNext() {
	s.state.BlockDevicePath = s.pathEntry.Text
	// Get actual partition kinds from combo (disk, or boot+root, etc.)
	kinds, err := provision.GetPartitionKindsForCombo(GlobalSettings.RepoDir, s.state.ComboID)
	if err != nil || len(kinds) == 0 {
		s.state.PartitionKinds = []string{"disk"}
	} else {
		s.state.PartitionKinds = kinds
	}
}

func (s *Step2StorageSelection) OnBack() {
	// Clear selection when going back
	s.deviceSelect.ClearSelected()
	s.pathEntry.SetText("")
}

func (s *Step2StorageSelection) OnShow() {
	// Auto-detect devices when step is shown
	if len(s.detectedDevices) == 0 {
		s.detectDevices()
	}
}

func (s *Step2StorageSelection) Validate() error {
	path := s.pathEntry.Text
	if path == "" {
		return fmt.Errorf("please enter target storage device path")
	}
	return provision.ValidateDevicePath(path)
}

// Step3Preview Step 3: Preview and confirm
type Step3Preview struct {
	previewText *widget.RichText
	progressBar *widget.ProgressBar
	progressLab *widget.Label
	wizard      *Wizard
	state       *WizardState
}

func NewStep3Preview(wizard *Wizard, state *WizardState) *Step3Preview {
	s := &Step3Preview{
		wizard: wizard,
		state:  state,
	}
	s.initUI()
	s.updatePreview()
	return s
}

func (s *Step3Preview) initUI() {
	s.previewText = widget.NewRichText()
	s.previewText.Wrapping = fyne.TextWrapWord

	s.progressBar = widget.NewProgressBar()
	s.progressBar.Hide()

	s.progressLab = widget.NewLabel("")
	s.progressLab.Hide()
}

func (s *Step3Preview) updatePreview() {
	flashNote := "Will perform flashing"
	if GlobalSettings.SkipFlash {
		flashNote = "Download and unpack only, no flashing"
	}

	// Handle empty values
	deviceName := s.state.DeviceName
	if deviceName == "" {
		deviceName = "Not selected"
	}

	variantName := s.state.VariantName
	if variantName == "" {
		variantName = "Not selected"
	}

	comboName := s.state.ComboName
	if comboName == "" {
		comboName = "Not selected"
	}

	targetPath := s.state.BlockDevicePath
	if targetPath == "" {
		targetPath = "Not selected"
	}

	s.previewText.Segments = []widget.RichTextSegment{
		&widget.TextSegment{Style: widget.RichTextStyleSubHeading, Text: "Flashing Preview\n\n"},
		&widget.TextSegment{Text: fmt.Sprintf("Device: %s\n", deviceName)},
		&widget.TextSegment{Text: fmt.Sprintf("Variant: %s\n", variantName)},
		&widget.TextSegment{Text: fmt.Sprintf("System: %s\n", comboName)},
		&widget.TextSegment{Text: fmt.Sprintf("Target: %s\n", targetPath)},
		&widget.TextSegment{Text: fmt.Sprintf("Mode: %s\n", flashNote)},
	}
	s.previewText.Refresh()
}

func (s *Step3Preview) GetTitle() string {
	return "Preview and Confirm"
}

func (s *Step3Preview) GetContent() fyne.CanvasObject {
	return container.NewVBox(
		descriptionLabel("Confirm the configuration above, then click Finish to start download and install."),
		stepGap(),
		s.previewText,
		stepGap(),
		s.progressBar,
		s.progressLab,
	)
}

func (s *Step3Preview) CanNext() bool {
	return true
}

func (s *Step3Preview) OnNext() {
	// Start provision - will be called from onFinish
}

func (s *Step3Preview) OnBack() {}

func (s *Step3Preview) OnShow() {
	// Update preview when step is shown
	s.updatePreview()
	// Hide progress elements initially
	s.progressBar.Hide()
	s.progressLab.Hide()
}

func (s *Step3Preview) Validate() error {
	return nil
}

func (s *Step3Preview) RunProvision() error {
	blkdevMap := provision.BuildHostBlkdevMap(s.state.BlockDevicePath, s.state.PartitionKinds)

	log.Printf("RunProvision: BlockDevicePath=%s, PartitionKinds=%v, blkdevMap=%v",
		s.state.BlockDevicePath, s.state.PartitionKinds, blkdevMap)

	opts := &provision.FlowOptions{
		RepoDir:       GlobalSettings.RepoDir,
		RepoURL:       GlobalSettings.RepoURL,
		RepoBranch:    GlobalSettings.RepoBranch,
		CacheDir:      GlobalSettings.CacheDir,
		SkipFlash:     GlobalSettings.SkipFlash,
		HostBlkdevMap: blkdevMap,
		OnProgress: func(current, total int64) {
			// Update progress bar
			if total > 0 {
				progress := float64(current) / float64(total)
				s.progressBar.SetValue(progress)
				s.progressBar.Refresh()
			}
		},
		OnStatus: func(status string) {
			// Update status label
			s.progressLab.SetText(status)
			s.progressLab.Refresh()
		},
	}

	sel := &provision.Selection{
		DeviceID:  s.state.DeviceID,
		VariantID: s.state.VariantID,
		ComboID:   s.state.ComboID,
	}

	log.Printf("Calling RunFlowWithSelection...")
	return provision.RunFlowWithSelection(opts, sel)
}

// RunProvisionAsync runs provision in background and shows progress.
func RunProvisionAsync(wizard *Wizard, preview *Step3Preview, window fyne.Window) {
	log.Printf("RunProvisionAsync called")

	// Show progress elements
	preview.progressBar.Show()
	preview.progressBar.SetValue(0)
	preview.progressBar.Refresh()
	preview.progressLab.Show()
	preview.progressLab.SetText("Starting...")
	preview.progressLab.Refresh()

	go func() {
		log.Printf("Starting provision in goroutine")
		err := preview.RunProvision()

		// Update UI on completion
		if err != nil {
			log.Printf("Provision error: %v", err)
			preview.progressLab.SetText("Error: " + err.Error())
			preview.progressLab.Refresh()
			dialog.ShowError(err, window)
		} else {
			preview.progressLab.SetText("Done!")
			preview.progressLab.Refresh()
			dialog.ShowInformation("Done", "Provision completed successfully!", window)
		}
		preview.progressBar.SetValue(1)
		preview.progressBar.Refresh()
	}()
}

