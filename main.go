// ruyi-gui-provision integrates provision-flow-go into a Fyne GUI.
// Provides device selection, system config, storage selection, and flashing wizard.
package main

import (
	"ruyi-gui-provision/ui"
)

func main() {
	app := ui.NewApp()
	_ = ui.NewMainWindow(app)
	app.Run()
}
