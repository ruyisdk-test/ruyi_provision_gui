package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"
)

// App represents the application
type App struct {
	fyneApp   fyne.App
	window    fyne.Window
	fontScale float32
	uiScale   float32
}

// NewApp creates a new application instance
func NewApp() *App {
	fyneApp := app.NewWithID("com.ruyi.provision-gui")
	prefs := fyneApp.Preferences()

	saved := prefs.StringWithFallback("theme", "dark")
	v := theme.VariantDark
	if saved == "light" {
		v = theme.VariantLight
	}

	fontScaleStr := prefs.StringWithFallback("fontScale", "1.0")
	fontScale, _ := strconv.ParseFloat(fontScaleStr, 32)
	if fontScale < 0.8 || fontScale > 1.5 {
		fontScale = 1.0
	}

	uiScaleStr := prefs.StringWithFallback("uiScale", "1.0")
	uiScale, _ := strconv.ParseFloat(uiScaleStr, 32)
	if uiScale < 0.8 || uiScale > 1.5 {
		uiScale = 1.0
	}

	a := &App{
		fyneApp:   fyneApp,
		fontScale: float32(fontScale),
		uiScale:   float32(uiScale),
	}

	a.applySettings(v)

	window := fyneApp.NewWindow("RuyiSDK Provision")
	window.Resize(fyne.NewSize(800, 500))
	window.CenterOnScreen()

	a.window = window

	window.SetCloseIntercept(func() {
		window.Close()
		a.fyneApp.Quit()
	})

	return a
}

// DefaultRepoDir returns a sensible default repo path (e.g. ./cache or provision-flow-go/cache)
func DefaultRepoDir() string {
	// Prefer provision-flow-go/cache if it exists
	cwd, _ := os.Getwd()
	candidates := []string{
		filepath.Join(cwd, "..", "provision-flow-go", "cache"),
		filepath.Join(cwd, "cache"),
		os.Getenv("RUYI_REPO_DIR"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	// Fallback: use user cache directory for better cross-platform support
	cacheHome := os.Getenv("LOCALAPPDATA") // Windows
	if cacheHome == "" {
		cacheHome = os.Getenv("XDG_CACHE_HOME") // Linux
	}
	if cacheHome == "" {
		homeDir, _ := os.UserHomeDir()
		cacheHome = filepath.Join(homeDir, ".cache") // Linux/macOS fallback
	}
	abs, _ := filepath.Abs(filepath.Join(cacheHome, "ruyi-gui", "packages-index"))
	return abs
}

// GetCacheDirInfo returns information about the cache directory for display
func GetCacheDirInfo() string {
	repoDir := DefaultRepoDir()
	repoURL := DefaultRepoURL()
	return fmt.Sprintf("Cache: %s\nSource: %s", repoDir, repoURL)
}

// DefaultRepoURL returns the default packages-index repository URL
func DefaultRepoURL() string {
	return "https://github.com/ruyisdk/packages-index"
}

// DefaultRepoURLs returns all mirror URLs to try (for fallback)
func DefaultRepoURLs() []string {
	return []string{
		"https://github.com/ruyisdk/packages-index",
	}
}

// DefaultRepoBranch returns the default branch to clone
func DefaultRepoBranch() string {
	return "main"
}

func (a *App) applySettings(variant fyne.ThemeVariant) {
	a.fyneApp.Settings().SetTheme(NewRuyiThemeWithScale(variant, a.fontScale))
	if a.window != nil {
		currentSize := a.window.Content().Size()
		if currentSize.Width == 0 || currentSize.Height == 0 {
			baseWidth := float32(800)
			baseHeight := float32(500)
			a.window.Resize(fyne.NewSize(baseWidth*a.uiScale, baseHeight*a.uiScale))
		}
	}
}

func (a *App) ThemePreference() string {
	return a.fyneApp.Preferences().StringWithFallback("theme", "dark")
}

func (a *App) ToggleTheme() {
	prefs := a.fyneApp.Preferences()
	current := prefs.StringWithFallback("theme", "dark")
	next := "light"
	v := theme.VariantLight
	if current == "light" {
		next = "dark"
		v = theme.VariantDark
	}
	prefs.SetString("theme", next)
	a.applySettings(v)
	a.window.Content().Refresh()
}

func (a *App) SetFontScale(scale float32) {
	if scale < 0.8 {
		scale = 0.8
	} else if scale > 1.5 {
		scale = 1.5
	}
	a.fontScale = scale
	a.fyneApp.Preferences().SetString("fontScale", strconv.FormatFloat(float64(scale), 'f', 2, 32))
	saved := a.fyneApp.Preferences().StringWithFallback("theme", "dark")
	v := theme.VariantDark
	if saved == "light" {
		v = theme.VariantLight
	}
	a.applySettings(v)
	a.window.Content().Refresh()
}

func (a *App) SetUIScale(scale float32) {
	if scale < 0.8 {
		scale = 0.8
	} else if scale > 1.5 {
		scale = 1.5
	}
	a.uiScale = scale
	a.fyneApp.Preferences().SetString("uiScale", strconv.FormatFloat(float64(scale), 'f', 2, 32))
	saved := a.fyneApp.Preferences().StringWithFallback("theme", "dark")
	v := theme.VariantDark
	if saved == "light" {
		v = theme.VariantLight
	}
	a.applySettings(v)
	if a.window != nil {
		a.window.Content().Refresh()
	}
}

func (a *App) GetFontScale() float32 {
	return a.fontScale
}

func (a *App) GetUIScale() float32 {
	return a.uiScale
}

func (a *App) Run() {
	a.window.ShowAndRun()
}

func (a *App) Quit() {
	a.fyneApp.Quit()
}

func (a *App) GetWindow() fyne.Window {
	return a.window
}
