package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const appearanceKey = "ui.appearance"

const appearanceSystem = "跟随系统"
const (
	appearanceCloudGray       = "cloud-gray"
	appearanceSeaSaltBlue     = "sea-salt-blue"
	appearanceGlacierCyan     = "glacier-cyan"
	appearanceMintGreen       = "mint-green"
	appearanceSageGreen       = "sage-green"
	appearanceCreamBeige      = "cream-beige"
	appearanceAlmondWarm      = "almond-warm"
	appearanceSakuraPink      = "sakura-pink"
	appearanceLavenderPurple  = "lavender-purple"
	appearanceDeepSeaNight    = "deep-sea-night"
	// Existing callers retain their semantic names; values are stable palette IDs.
	appearanceLight = appearanceCloudGray
	appearanceDark  = appearanceDeepSeaNight
)

var appearanceThemeIDs = []string{
	appearanceCloudGray, appearanceSeaSaltBlue, appearanceGlacierCyan,
	appearanceMintGreen, appearanceSageGreen, appearanceCreamBeige,
	appearanceAlmondWarm, appearanceSakuraPink, appearanceLavenderPurple,
	appearanceDeepSeaNight,
}

type appearancePalette struct {
	label string
	light map[fyne.ThemeColorName]color.NRGBA
	dark  map[fyne.ThemeColorName]color.NRGBA
}

// Wrap the platform theme instead of replacing it: keep Windows Chinese fonts,
// typography, icons and platform-specific behavior.
type studioTheme struct {
	fyne.Theme
	mode string
}

func normalizeAppearance(mode string) string {
	if mode == appearanceSystem {
		return appearanceSystem
	}
	if mode == "浅色" {
		return appearanceCloudGray
	}
	if mode == "深色" {
		return appearanceDeepSeaNight
	}
	if _, ok := appearancePalettes[mode]; ok {
		return mode
	}
	return appearanceSystem
}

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

func clonePalette(base map[fyne.ThemeColorName]color.NRGBA) map[fyne.ThemeColorName]color.NRGBA {
	out := make(map[fyne.ThemeColorName]color.NRGBA, len(base))
	for key, value := range base {
		out[key] = value
	}
	return out
}

func buildAppearancePalette(label string, lightSurface, lightButton, lightAccent, darkSurface, darkButton, darkAccent uint32) appearancePalette {
	light := clonePalette(softLightPalette)
	light[theme.ColorNameBackground] = softRGB(lightSurface)
	light[theme.ColorNameInputBackground] = softRGB(lightSurface + 0x060606)
	light[theme.ColorNameOverlayBackground] = softRGB(lightSurface + 0x040404)
	light[theme.ColorNameMenuBackground] = softRGB(lightSurface + 0x030303)
	light[theme.ColorNameHeaderBackground] = softRGB(lightButton)
	light[theme.ColorNameButton] = softRGB(lightButton)
	light[theme.ColorNameDisabledButton] = softRGB(lightButton + 0x050505)
	light[theme.ColorNameSelection] = softRGB(lightButton - 0x080808)
	light[theme.ColorNameHover] = softRGB(lightButton - 0x040404)
	light[theme.ColorNamePressed] = softRGB(lightButton - 0x080808)
	light[theme.ColorNamePrimary] = softRGB(lightAccent)
	light[theme.ColorNameFocus] = softRGB(lightAccent)
	dark := clonePalette(softDarkPalette)
	dark[theme.ColorNameBackground] = softRGB(darkSurface)
	dark[theme.ColorNameInputBackground] = softRGB(darkSurface + 0x070707)
	dark[theme.ColorNameOverlayBackground] = softRGB(darkSurface + 0x090909)
	dark[theme.ColorNameMenuBackground] = softRGB(darkSurface + 0x050505)
	dark[theme.ColorNameHeaderBackground] = softRGB(darkButton)
	dark[theme.ColorNameButton] = softRGB(darkButton)
	dark[theme.ColorNameDisabledButton] = softRGB(darkButton - 0x040404)
	dark[theme.ColorNameSelection] = softRGB(darkButton + 0x050505)
	dark[theme.ColorNameHover] = softRGB(darkButton + 0x030303)
	dark[theme.ColorNamePressed] = softRGB(darkButton + 0x050505)
	dark[theme.ColorNamePrimary] = softRGB(darkAccent)
	dark[theme.ColorNameFocus] = softRGB(darkAccent)
	return appearancePalette{label: label, light: light, dark: dark}
}

var appearancePalettes = map[string]appearancePalette{
	appearanceCloudGray:      buildAppearancePalette("云雾灰", 0xf3f5f4, 0xe3ebed, 0x526f82, 0x252f35, 0x34434a, 0xa1bcca),
	appearanceSeaSaltBlue:    buildAppearancePalette("海盐蓝", 0xf0f5f8, 0xe0eaf0, 0x4c6d86, 0x25313b, 0x354754, 0xa7c5d8),
	appearanceGlacierCyan:    buildAppearancePalette("冰川青", 0xeff7f7, 0xdfeeee, 0x426f78, 0x243439, 0x33494e, 0xa2cdd0),
	appearanceMintGreen:      buildAppearancePalette("薄荷绿", 0xf0f7f2, 0xe0eee5, 0x4b705d, 0x26352f, 0x354a40, 0xaed2bb),
	appearanceSageGreen:      buildAppearancePalette("鼠尾草绿", 0xf2f6f0, 0xe3ecdf, 0x5c7055, 0x2b352e, 0x3c493c, 0xb9cfae),
	appearanceCreamBeige:     buildAppearancePalette("奶油米", 0xf8f5ed, 0xeee7d8, 0x796849, 0x38342d, 0x4a4337, 0xd8c8a7),
	appearanceAlmondWarm:     buildAppearancePalette("杏仁暖", 0xf8f2ec, 0xefe2d7, 0x805e4b, 0x3a302c, 0x4d3e37, 0xd8b9a7),
	appearanceSakuraPink:     buildAppearancePalette("樱花粉", 0xf9f1f4, 0xf0e0e7, 0x80586d, 0x392d34, 0x4c3944, 0xd7b3c3),
	appearanceLavenderPurple: buildAppearancePalette("薰衣草紫", 0xf5f2fa, 0xe9e2f3, 0x6b5a83, 0x322f3d, 0x443e52, 0xc4b7dd),
	appearanceDeepSeaNight:   buildAppearancePalette("深海夜色", 0xeef3f7, 0xdce7ef, 0x496c89, 0x202d3a, 0x304252, 0xa8c7df),
}

func (t studioTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if t.mode != appearanceSystem {
		if palette, ok := appearancePalettes[t.mode]; ok {
			colors := palette.light
			if variant == theme.VariantDark {
				colors = palette.dark
			}
			if value, ok := colors[name]; ok {
				return value
			}
		}
	}
	return t.Theme.Color(name, variant)
}

type appearanceControls struct {
	selector *widget.Select
}

func appearanceOptions() []string {
	out := []string{appearanceSystem}
	for _, id := range appearanceThemeIDs {
		out = append(out, id)
	}
	return out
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
	selectMode := widget.NewSelect(appearanceOptions(), nil)
	mode := normalizeAppearance(app.Preferences().String(appearanceKey))
	selectMode.SetSelected(mode)
	apply(mode)
	selectMode.OnChanged = apply
	return &appearanceControls{selector: selectMode}
}

func sectionTitle(title string) *widget.Label {
	return widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}
