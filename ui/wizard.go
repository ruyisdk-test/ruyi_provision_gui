package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// WizardStep wizard step interface
type WizardStep interface {
	GetTitle() string
	GetContent() fyne.CanvasObject
	CanNext() bool
	OnNext()
	OnBack()
	Validate() error
}

// StepWithShow is an optional interface for steps that need to be notified when shown
type StepWithShow interface {
	WizardStep
	OnShow()
}

// Wizard is the step-by-step wizard component
type Wizard struct {
	window      fyne.Window
	app         *App
	steps       []WizardStep
	currentStep int
	content     *widget.Card
	titleText   *widget.RichText
	backBtn     *widget.Button
	nextBtn     *widget.Button
	cancelBtn   *widget.Button
	themeBtn    *widget.Button
	settingsBtn *widget.Button
	onFinish    func()
	onCancel    func()
}

func NewWizard(window fyne.Window, app *App, steps []WizardStep) *Wizard {
	w := &Wizard{
		window:      window,
		app:         app,
		steps:       steps,
		currentStep: 0,
	}
	w.initUI()
	w.showStep(0)
	return w
}

func (w *Wizard) initUI() {
	w.titleText = widget.NewRichText(
		&widget.TextSegment{Style: widget.RichTextStyleSubHeading, Text: ""},
	)

	emptyContent := container.NewVBox()
	w.content = widget.NewCard("", "", emptyContent)

	w.backBtn = widget.NewButton("Back", w.previousStep)
	w.backBtn.Disable()
	w.nextBtn = widget.NewButton("Next", w.nextStep)
	w.cancelBtn = widget.NewButton("Cancel", func() {
		if w.onCancel != nil {
			w.onCancel()
		}
	})

	buttonArea := container.NewHBox(
		w.cancelBtn,
		layout.NewSpacer(),
		w.backBtn,
		w.nextBtn,
	)

	scrollContent := container.NewScroll(w.content)
	scrollContent.SetMinSize(fyne.NewSize(0, 200))
	stepArea := container.NewBorder(
		w.titleText,
		buttonArea,
		nil, nil,
		scrollContent,
	)

	var topBar fyne.CanvasObject
	if w.app != nil {
		title := widget.NewRichText(
			&widget.TextSegment{Style: widget.RichTextStyleSubHeading, Text: "RuyiSDK Provision"},
		)
		w.themeBtn = widget.NewButton("", func() {
			w.app.ToggleTheme()
			w.updateThemeButton()
		})
		w.themeBtn.Importance = widget.LowImportance
		w.updateThemeButton()

		w.settingsBtn = widget.NewButton("⚙", func() {
			ShowSettingsDialog(w.app, w.window)
		})
		w.settingsBtn.Importance = widget.LowImportance

		rightButtons := container.NewHBox(w.settingsBtn, w.themeBtn)
		bar := container.NewBorder(nil, nil, title, rightButtons, layout.NewSpacer())
		topBar = container.NewVBox(bar, widget.NewSeparator())
	} else {
		topBar = nil
	}

	mainBorder := container.NewBorder(
		topBar,
		nil, nil, nil,
		stepArea,
	)

	w.window.SetContent(mainBorder)
}

func (w *Wizard) showStep(index int) {
	if index < 0 || index >= len(w.steps) {
		return
	}

	w.currentStep = index
	step := w.steps[index]

	t := fmt.Sprintf("Step %d of %d: %s", index+1, len(w.steps), step.GetTitle())
	w.titleText.Segments = []widget.RichTextSegment{
		&widget.TextSegment{Style: widget.RichTextStyleSubHeading, Text: t},
	}
	w.titleText.Refresh()

	stepContent := step.GetContent()
	w.content.SetContent(stepContent)
	w.content.Refresh()

	// Call OnShow if step implements it
	if stepWithShow, ok := step.(StepWithShow); ok {
		stepWithShow.OnShow()
	}

	if index == 0 {
		w.backBtn.Disable()
	} else {
		w.backBtn.Enable()
	}

	if index == len(w.steps)-1 {
		w.nextBtn.SetText("Finish")
	} else {
		w.nextBtn.SetText("Next")
	}

	w.nextBtn.Enable()
}

func (w *Wizard) nextStep() {
	current := w.steps[w.currentStep]

	if err := current.Validate(); err != nil {
		dialog.ShowError(err, w.window)
		return
	}

	current.OnNext()

	if w.currentStep == len(w.steps)-1 {
		if w.onFinish != nil {
			w.onFinish()
		}
		return
	}

	w.showStep(w.currentStep + 1)
}

func (w *Wizard) previousStep() {
	if w.currentStep > 0 {
		w.steps[w.currentStep].OnBack()
		w.showStep(w.currentStep - 1)
	}
}

func (w *Wizard) SetOnFinish(callback func()) {
	w.onFinish = callback
}

func (w *Wizard) SetOnCancel(callback func()) {
	w.onCancel = callback
}

func (w *Wizard) UpdateNextButton() {
	w.nextBtn.Enable()
}

func (w *Wizard) updateThemeButton() {
	if w.themeBtn == nil || w.app == nil {
		return
	}
	if w.app.ThemePreference() == "light" {
		w.themeBtn.SetText("Dark")
	} else {
		w.themeBtn.SetText("Light")
	}
}
