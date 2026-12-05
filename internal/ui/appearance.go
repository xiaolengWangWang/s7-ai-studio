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

// Soft industrial colors cover the workspace and dialogs, not just the accent.
func softRGB(rgb uint32) color.NRGBA {
	return color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 0xff}
}

var softLightPalette = map[fyne.ThemeColorName]color.NRGBA{
	theme.ColorNameBackground: softRGB(0xf3f5f4),
	theme.ColorNameForeground: softRGB(0x34454d),
	theme.ColorNameButton: softRGB(0xe3ebed),
	theme.ColorNameInputBackground: softRGB(0xfbfcfb),
	theme.ColorNameInputBorder: softRGB(0x819397),
	theme.ColorNameHeaderBackground: softRGB(0xe4ebe9),
	theme.ColorNameMenuBackground: softRGB(0xf7f9f8),
	theme.ColorNameOverlayBackground: softRGB(0xf9faf9),
	theme.ColorNameSeparator: softRGB(0xd2dddc),
	theme.ColorNamePrimary: softRGB(0x526f82),
	theme.ColorNameSuccess: softRGB(0x35684f),
	theme.ColorNameWarning: softRGB(0x895425),
	theme.ColorNameError: softRGB(0xa13e43),
	theme.ColorNameHyperlink: softRGB(0x405f72),
	theme.ColorNamePlaceHolder: softRGB(0x52636a),
	theme.ColorNameDisabled: softRGB(0x7b898d),
	theme.ColorNameDisabledButton: softRGB(0xe8edec),
	theme.ColorNameHover: softRGB(0xdce7e9),
	theme.ColorNamePressed: softRGB(0xd5e4e7),
	theme.ColorNameSelection: softRGB(0xd5e4e7),
	theme.ColorNameFocus: softRGB(0x526f82),
	theme.ColorNameScrollBar: softRGB(0x879d9f),
	theme.ColorNameForegroundOnPrimary: softRGB(0xffffff),
	theme.ColorNameForegroundOnSuccess: softRGB(0xffffff),
	theme.ColorNameForegroundOnWarning: softRGB(0xffffff),
	theme.ColorNameForegroundOnError: softRGB(0xffffff),
}

var softDarkPalette = map[fyne.ThemeColorName]color.NRGBA{
	theme.ColorNameBackground: softRGB(0x252f35),
	theme.ColorNameForeground: softRGB(0xe0e8e7),
	theme.ColorNameButton: softRGB(0x34434a),
	theme.ColorNameInputBackground: softRGB(0x2c3940),
	theme.ColorNameInputBorder: softRGB(0x778e95),
	theme.ColorNameHeaderBackground: softRGB(0x34434a),
	theme.ColorNameMenuBackground: softRGB(0x2e3b42),
	theme.ColorNameOverlayBackground: softRGB(0x303e45),
	theme.ColorNameSeparator: softRGB(0x485c64),
	theme.ColorNamePrimary: softRGB(0xa1bcca),
	theme.ColorNameSuccess: softRGB(0xb3d5bf),
	theme.ColorNameWarning: softRGB(0xe9ca9f),
	theme.ColorNameError: softRGB(0xf0b9bb),
	theme.ColorNameHyperlink: softRGB(0xb4d0dd),
	theme.ColorNamePlaceHolder: softRGB(0xbac9cb),
	theme.ColorNameDisabled: softRGB(0x849497),
	theme.ColorNameDisabledButton: softRGB(0x303b41),
	theme.ColorNameHover: softRGB(0x384950),
	theme.ColorNamePressed: softRGB(0x36474e),
	theme.ColorNameSelection: softRGB(0x36474e),
	theme.ColorNameFocus: softRGB(0xa1bcca),
	theme.ColorNameScrollBar: softRGB(0x80969d),
	theme.ColorNameForegroundOnPrimary: softRGB(0x26353b),
	theme.ColorNameForegroundOnSuccess: softRGB(0x26353b),
	theme.ColorNameForegroundOnWarning: softRGB(0x332e27),
	theme.ColorNameForegroundOnError: softRGB(0x382b30),
}

func (t studioTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch t.mode {
	case appearanceLight:
		variant = theme.VariantLight
	case appearanceDark:
		variant = theme.VariantDark
	}
	palette := softLightPalette
	if variant == theme.VariantDark {
		palette = softDarkPalette
	}
	if value, ok := palette[name]; ok {
		return value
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
