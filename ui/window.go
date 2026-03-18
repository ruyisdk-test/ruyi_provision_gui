package ui

import (
	"log"
	"fyne.io/fyne/v2"
)

// MainWindow is the main window component
type MainWindow struct {
	window fyne.Window
	wizard *Wizard
	app    *App
	state  *WizardState
}

// NewMainWindow creates the main window
func NewMainWindow(app *App) *MainWindow {
	initSettings()
	mw := &MainWindow{
		window: app.GetWindow(),
		app:    app,
		state:  NewWizardState(),
	}
	mw.initWizard()
	return mw
}

// initWizard initializes the wizard
func (mw *MainWindow) initWizard() {
	step1 := NewStep1DeviceSelection(nil, mw.state)
	step2 := NewStep2StorageSelection(nil, mw.state)
	step3 := NewStep3Preview(nil, mw.state)

	wizard := NewWizard(mw.window, mw.app, []WizardStep{
		step1,
		step2,
		step3,
	})

	step1.wizard = wizard
	step2.wizard = wizard
	step3.wizard = wizard

	wizard.SetOnFinish(func() {
		mw.onFinish(step3)
	})

	wizard.SetOnCancel(func() {
		mw.window.Close()
		mw.app.Quit()
	})

	mw.wizard = wizard
}

// onFinish runs provision when wizard completes
func (m *MainWindow) onFinish(preview *Step3Preview) {
	// Update preview with latest state before run
	preview.updatePreview()

	log.Printf("onFinish called - BlockDevicePath=%s, DeviceID=%s",
		preview.state.BlockDevicePath, preview.state.DeviceID)

	RunProvisionAsync(m.wizard, preview, m.window)
}
