package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

var _ fyne.Theme = (*ruyiTheme)(nil)

type ruyiTheme struct {
	base      fyne.Theme
	fontScale float32
	variant   fyne.ThemeVariant
}

func NewRuyiTheme(variant fyne.ThemeVariant) fyne.Theme {
	return NewRuyiThemeWithScale(variant, 1.0)
}

func NewRuyiThemeWithScale(variant fyne.ThemeVariant, fontScale float32) fyne.Theme {
	var base fyne.Theme
	if variant == theme.VariantDark {
		base = theme.DarkTheme()
	} else {
		base = theme.LightTheme()
	}
	if fontScale < 0.8 {
		fontScale = 0.8
	} else if fontScale > 1.5 {
		fontScale = 1.5
	}
	return &ruyiTheme{base: base, fontScale: fontScale, variant: variant}
}

func (t *ruyiTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if t.variant == theme.VariantLight {
		return ruyiLightColor(name)
	}
	return ruyiDarkColor(name)
}

func ruyiDarkColor(name fyne.ThemeColorName) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 0x1a, G: 0x1a, B: 0x24, A: 0xff}
	case theme.ColorNameButton:
		return color.NRGBA{R: 0x2d, G: 0x2d, B: 0x3a, A: 0xff}
	case theme.ColorNameDisabledButton:
		return color.NRGBA{R: 0x25, G: 0x25, B: 0x30, A: 0xff}
	case theme.ColorNameDisabled:
		return color.NRGBA{R: 0x55, G: 0x55, B: 0x62, A: 0xff}
	case theme.ColorNameError:
		return color.NRGBA{R: 0xf3, G: 0x71, B: 0x71, A: 0xff}
	case theme.ColorNameFocus:
		return color.NRGBA{R: 0x7c, G: 0xa2, B: 0xf7, A: 0x4d}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 0xcd, G: 0xd6, B: 0xf4, A: 0xff}
	case theme.ColorNameHeaderBackground:
		return color.NRGBA{R: 0x1f, G: 0x1f, B: 0x2b, A: 0xff}
	case theme.ColorNameHover:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x0c}
	case theme.ColorNameHyperlink:
		return color.NRGBA{R: 0x7c, G: 0xa2, B: 0xf7, A: 0xff}
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 0x24, G: 0x24, B: 0x32, A: 0xff}
	case theme.ColorNameInputBorder:
		return color.NRGBA{R: 0x44, G: 0x44, B: 0x52, A: 0xff}
	case theme.ColorNameMenuBackground:
		return color.NRGBA{R: 0x2d, G: 0x2d, B: 0x3a, A: 0xff}
	case theme.ColorNameOverlayBackground:
		return color.NRGBA{R: 0x1f, G: 0x1f, B: 0x2b, A: 0xff}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 0x94, G: 0x9d, B: 0xb8, A: 0xff}
	case theme.ColorNamePressed:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x18}
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 0x7c, G: 0xa2, B: 0xf7, A: 0xff}
	case theme.ColorNameScrollBar:
		return color.NRGBA{R: 0xb4, G: 0xb4, B: 0xc0, A: 0x99}
	case theme.ColorNameSelection:
		return color.NRGBA{R: 0x7c, G: 0xa2, B: 0xf7, A: 0x40}
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 0x3d, G: 0x3d, B: 0x4a, A: 0xff}
	case theme.ColorNameShadow:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x50}
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 0x9e, G: 0xce, B: 0x6a, A: 0xff}
	case theme.ColorNameWarning:
		return color.NRGBA{R: 0xe0, G: 0xc0, B: 0x68, A: 0xff}
	default:
		return theme.DarkTheme().Color(name, theme.VariantDark)
	}
}

func ruyiLightColor(name fyne.ThemeColorName) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 0xf8, G: 0xfa, B: 0xfc, A: 0xff}
	case theme.ColorNameButton:
		return color.NRGBA{R: 0xf1, G: 0xf5, B: 0xf9, A: 0xff}
	case theme.ColorNameDisabledButton:
		return color.NRGBA{R: 0xf1, G: 0xf5, B: 0xf9, A: 0xff}
	case theme.ColorNameDisabled:
		return color.NRGBA{R: 0x94, G: 0xa3, B: 0xb8, A: 0xff}
	case theme.ColorNameError:
		return color.NRGBA{R: 0xdc, G: 0x26, B: 0x26, A: 0xff}
	case theme.ColorNameFocus:
		return color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0x40}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 0x33, G: 0x41, B: 0x55, A: 0xff}
	case theme.ColorNameHeaderBackground:
		return color.NRGBA{R: 0xf1, G: 0xf5, B: 0xf9, A: 0xff}
	case theme.ColorNameHover:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x06}
	case theme.ColorNameHyperlink:
		return color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0xff}
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	case theme.ColorNameInputBorder:
		return color.NRGBA{R: 0xe2, G: 0xe8, B: 0xf0, A: 0xff}
	case theme.ColorNameMenuBackground:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	case theme.ColorNameOverlayBackground:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 0x94, G: 0xa3, B: 0xb8, A: 0xff}
	case theme.ColorNamePressed:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x0c}
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0xff}
	case theme.ColorNameScrollBar:
		return color.NRGBA{R: 0x94, G: 0xa3, B: 0xb8, A: 0x99}
	case theme.ColorNameSelection:
		return color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0x25}
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 0xe2, G: 0xe8, B: 0xf0, A: 0xff}
	case theme.ColorNameShadow:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x28}
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 0x16, G: 0xa3, B: 0x4a, A: 0xff}
	case theme.ColorNameWarning:
		return color.NRGBA{R: 0xca, G: 0x8a, B: 0x04, A: 0xff}
	default:
		return theme.LightTheme().Color(name, theme.VariantLight)
	}
}

func (t *ruyiTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *ruyiTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *ruyiTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 16 * t.fontScale
	case theme.SizeNameHeadingText:
		return 24 * t.fontScale
	case theme.SizeNameSubHeadingText:
		return 20 * t.fontScale
	case theme.SizeNameCaptionText:
		return 14 * t.fontScale
	case theme.SizeNamePadding:
		return 8
	case theme.SizeNameInnerPadding:
		return 6
	case theme.SizeNameLineSpacing:
		return 4
	case theme.SizeNameScrollBar:
		return 16
	case theme.SizeNameScrollBarSmall:
		return 12
	case theme.SizeNameInlineIcon:
		return 24
	case theme.SizeNameInputRadius:
		return 6
	case theme.SizeNameSelectionRadius:
		return 6
	case theme.SizeNameSeparatorThickness:
		return 1
	default:
		return t.base.Size(name)
	}
}
