package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const appearanceKey = "ui.appearance"
const (
	appearanceSystem = "跟随系统"
	appearanceLight = "浅色"
	appearanceDark = "深色"
)

// Wrap the platform theme instead of replacing it: keep Windows Chinese fonts,
// typography, icons and platform-specific behavior.
type studioTheme struct {
	fyne.Theme
	mode string
}

func normalizeAppearance(mode string) string {
	switch mode {
	case appearanceLight, appearanceDark:
		return mode
	default:
		return appearanceSystem
	}
}

func (t studioTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch t.mode {
	case appearanceLight:
		variant = theme.VariantLight
	case appearanceDark:
		variant = theme.VariantDark
	}
	// Industrial blue accent. Use high contrast semantic colors on both modes.
	if variant == theme.VariantLight {
		switch name {
		case theme.ColorNamePrimary:
			return color.NRGBA{R: 0x17, G: 0x50, B: 0x9c, A: 0xff}
		case theme.ColorNameSuccess:
			return color.NRGBA{R: 0x21, G: 0x70, B: 0x40, A: 0xff}
		case theme.ColorNameWarning:
			return color.NRGBA{R: 0x9a, G: 0x4b, B: 0x08, A: 0xff}
		case theme.ColorNameError:
			return color.NRGBA{R: 0xb9, G: 0x28, B: 0x30, A: 0xff}
		}
	} else {
		switch name {
		case theme.ColorNamePrimary:
			return color.NRGBA{R: 0x47, G: 0x86, B: 0xd5, A: 0xff}
		case theme.ColorNameSuccess:
			return color.NRGBA{R: 0x75, G: 0xd5, B: 0xa2, A: 0xff}
		case theme.ColorNameWarning:
			return color.NRGBA{R: 0xff, G: 0xc3, B: 0x72, A: 0xff}
		case theme.ColorNameError:
			return color.NRGBA{R: 0xff, G: 0x97, B: 0x99, A: 0xff}
		}
	}
	return t.Theme.Color(name, variant)
}

type appearanceControls struct {
	selector *widget.Select
}

func newAppearanceControls(app fyne.App) *appearanceControls {
	base := app.Settings().Theme()
	if previous, ok := base.(studioTheme); ok {
		base = previous.Theme
	}
	if base == nil {
		base = theme.DefaultTheme()
	}
	apply := func(mode string) {
		mode = normalizeAppearance(mode)
		app.Settings().SetTheme(studioTheme{Theme: base, mode: mode})
		app.Preferences().SetString(appearanceKey, mode)
	}
	selectMode := widget.NewSelect([]string{appearanceSystem, appearanceLight, appearanceDark}, nil)
	mode := normalizeAppearance(app.Preferences().String(appearanceKey))
	selectMode.SetSelected(mode)
	apply(mode)
	selectMode.OnChanged = apply
	return &appearanceControls{selector: selectMode}
}

func sectionTitle(title string) *widget.Label {
	return widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}
