package ui

import (
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// ProvisionSettings holds repo and flow options for the provision GUI.
type ProvisionSettings struct {
	RepoDir   string
	RepoURL   string
	CacheDir  string
	SkipFlash bool
}

// GlobalSettings is the shared provision settings (loaded from prefs, editable in dialog).
var GlobalSettings = &ProvisionSettings{
	RepoDir:   "",
	RepoURL:   "",
	CacheDir:  "",
	SkipFlash: false, // Default to enable flashing on all platforms
}

func initSettings() {
	if GlobalSettings.RepoDir == "" {
		GlobalSettings.RepoDir = DefaultRepoDir()
		GlobalSettings.CacheDir = GlobalSettings.RepoDir
	}
	// Set default URL if not provided
	if GlobalSettings.RepoURL == "" {
		GlobalSettings.RepoURL = DefaultRepoURL()
	}
}

// ShowSettingsDialog shows the settings dialog with repo path, etc.
func ShowSettingsDialog(app *App, window fyne.Window) {
	repoDirEntry := widget.NewEntry()
	repoDirEntry.SetText(GlobalSettings.RepoDir)
	repoDirEntry.SetPlaceHolder("e.g. /path/to/packages-index")

	repoURLEntry := widget.NewEntry()
	repoURLEntry.SetText(GlobalSettings.RepoURL)
	if GlobalSettings.RepoURL == "" {
		repoURLEntry.SetText(DefaultRepoURL())
	}
	repoURLEntry.SetPlaceHolder("Snapshot release base URL")

	skipFlashCheck := widget.NewCheck("Skip actual flashing (download and unpack only)", func(checked bool) {
		GlobalSettings.SkipFlash = checked
	})
	skipFlashCheck.SetChecked(GlobalSettings.SkipFlash)

	browseBtn := widget.NewButton("Browse repo directory...", func() {
		d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err == nil && uri != nil {
				path := uri.Path()
				repoDirEntry.SetText(path)
			}
		}, window)
		d.Show()
	})

	fontScaleLabel := widget.NewLabel(fmt.Sprintf("Font size: %.1f", app.GetFontScale()))
	fontScaleSlider := widget.NewSlider(0.8, 1.5)
	fontScaleSlider.SetValue(float64(app.GetFontScale()))
	fontScaleSlider.Step = 0.1
	fontScaleSlider.OnChanged = func(value float64) {
		fontScaleLabel.SetText(fmt.Sprintf("Font size: %.1f", value))
	}

	uiScaleLabel := widget.NewLabel(fmt.Sprintf("UI scale: %.1f", app.GetUIScale()))
	uiScaleSlider := widget.NewSlider(0.8, 1.5)
	uiScaleSlider.SetValue(float64(app.GetUIScale()))
	uiScaleSlider.Step = 0.1
	uiScaleSlider.OnChanged = func(value float64) {
		uiScaleLabel.SetText(fmt.Sprintf("UI scale: %.1f", value))
	}

	applyBtn := widget.NewButton("Apply", func() {
		repoDir := repoDirEntry.Text
		if repoDir == "" {
			repoDir = DefaultRepoDir()
		}
		absDir, err := filepath.Abs(repoDir)
		if err != nil {
			absDir = repoDir
		}

		// If the snapshot directory is missing, Step 1 will download it later.
		GlobalSettings.RepoDir = absDir
		GlobalSettings.RepoURL = repoURLEntry.Text
		if GlobalSettings.RepoURL == "" {
			GlobalSettings.RepoURL = DefaultRepoURL()
		}
		GlobalSettings.CacheDir = absDir
		GlobalSettings.SkipFlash = skipFlashCheck.Checked

		app.SetFontScale(float32(fontScaleSlider.Value))
		app.SetUIScale(float32(uiScaleSlider.Value))

		dialog.ShowInformation("Settings applied", "Repo path and options updated. Go back to Step 1 and click Refresh to reload devices.", window)
	})

	resetBtn := widget.NewButton("Reset", func() {
		repoDirEntry.SetText(DefaultRepoDir())
		repoURLEntry.SetText("")
		skipFlashCheck.SetChecked(false)
		fontScaleSlider.SetValue(1.0)
		uiScaleSlider.SetValue(1.0)
		fontScaleLabel.SetText("Font size: 1.0")
		uiScaleLabel.SetText("UI scale: 1.0")
	})

	var settingsDialog *dialog.CustomDialog
	cancelBtn := widget.NewButton("Cancel", func() {
		if settingsDialog != nil {
			settingsDialog.Hide()
		}
	})

	repoCard := widget.NewCard("", "Provision repository", container.NewVBox(
		widget.NewLabel("Snapshot directory (packages-index):"),
		container.NewBorder(nil, nil, nil, browseBtn, repoDirEntry),
		widget.NewLabel("Snapshot release base URL:"),
		repoURLEntry,
		skipFlashCheck,
	))

	uiCard := widget.NewCard("", "UI settings", container.NewVBox(
		fontScaleLabel,
		fontScaleSlider,
		uiScaleLabel,
		uiScaleSlider,
	))

	buttonBar := container.NewHBox(
		resetBtn,
		layout.NewSpacer(),
		cancelBtn,
		applyBtn,
	)

	scrollContent := container.NewVBox(repoCard, uiCard)
	scroll := container.NewScroll(scrollContent)
	scroll.SetMinSize(fyne.NewSize(450, 300))

	content := container.NewBorder(
		nil,
		buttonBar,
		nil, nil,
		scroll,
	)

	settingsDialog = dialog.NewCustom("Settings", "Close", content, window)
	settingsDialog.Resize(fyne.NewSize(500, 450))

	originalApply := applyBtn.OnTapped
	applyBtn.OnTapped = func() {
		originalApply()
		if settingsDialog != nil {
			settingsDialog.Hide()
		}
	}

	settingsDialog.Show()
}
