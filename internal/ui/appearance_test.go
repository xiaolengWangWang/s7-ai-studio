package ui

import (
	"image/color"
	"math"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"s7-ai-studio/internal/device"
)

func TestAppearancePreservesPlatformThemeAndPreference(t *testing.T) {
	d, _ := desktop(t, "")
	for _, mode := range []string{appearanceLight, appearanceDark, appearanceSystem} {
		d.appearance.selector.SetSelected(mode)
		th, ok := d.app.Settings().Theme().(studioTheme)
		if !ok || th.mode != mode || th.Theme == nil || d.app.Preferences().String(appearanceKey) != mode {
			t.Fatalf("theme not applied: %s", mode)
		}
		if th.Font(fyne.TextStyle{}).Name() != th.Theme.Font(fyne.TextStyle{}).Name() {
			t.Fatal("platform font lost")
		}
		if mode != appearanceSystem {
			palette := appearancePalettes[mode]
			if th.Color(theme.ColorNameBackground, theme.VariantLight) != palette.light[theme.ColorNameBackground] {
				t.Fatalf("%s did not apply its light variant", mode)
			}
			if th.Color(theme.ColorNameBackground, theme.VariantDark) != palette.dark[theme.ColorNameBackground] {
				t.Fatalf("%s did not apply its dark variant", mode)
			}
		}
	}
}

func TestResultSummaryDistinguishesQuality(t *testing.T) {
	results := []device.ReadResult{{Quality: "GOOD"}, {Quality: "BAD"}, {Quality: "UNKNOWN"}}
	if got := resultQualitySummary(results); got != "点位 3 · 正常 1 · 异常 1 · 未知 1" {
		t.Fatal(got)
	}
}

func saveUISnapshot(t *testing.T, d *Desktop, name string) {
	t.Helper()
	dir := os.Getenv("S7_AI_SNAPSHOT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	im := d.Window().Canvas().Capture()
	if im.Bounds().Dx() < 800 || im.Bounds().Dy() < 600 {
		t.Fatalf("snapshot too small: %v", im.Bounds())
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, im)
	closeErr := f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}

func TestWorkspaceAppearanceSnapshots(t *testing.T) {
	d, _ := desktop(t, "")
	d.Window().Resize(fyne.NewSize(1180, 820))
	d.Window().Canvas().Content().Resize(fyne.NewSize(1180, 820))

	// Capture every named palette on the runner's active OS variant. The unit
	// tests separately validate both light and dark color maps for each theme.
	d.appearance.selector.SetSelected(appearanceSystem)
	saveUISnapshot(t, d, "workspace-system")
	for _, id := range appearanceThemeIDs {
		d.appearance.selector.SetSelected(id)
		saveUISnapshot(t, d, "workspace-"+id)
	}
}

func paletteLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	linear := func(v uint32) float64 {
		s := float64(v) / 65535
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

func paletteContrast(a, b color.Color) float64 {
	x, y := paletteLuminance(a), paletteLuminance(b)
	return (math.Max(x, y)+0.05)/(math.Min(x, y)+0.05)
}

func TestSoftThemeSemanticContrast(t *testing.T) {
	for _, palette := range []map[fyne.ThemeColorName]color.NRGBA{softLightPalette, softDarkPalette} {
		for _, fg := range []fyne.ThemeColorName{theme.ColorNameForeground, theme.ColorNameSuccess, theme.ColorNameWarning, theme.ColorNameError, theme.ColorNameHyperlink, theme.ColorNamePlaceHolder} {
			for _, bg := range []fyne.ThemeColorName{theme.ColorNameBackground, theme.ColorNameInputBackground, theme.ColorNameOverlayBackground, theme.ColorNameHeaderBackground, theme.ColorNameButton, theme.ColorNameSelection, theme.ColorNameMenuBackground, theme.ColorNameHover, theme.ColorNamePressed} {
				if ratio := paletteContrast(palette[fg], palette[bg]); ratio < 4.5 {
					t.Errorf("%s on %s: %.2f < 4.5", fg, bg, ratio)
				}
			}
		}
		for _, pair := range [][2]fyne.ThemeColorName{
			{theme.ColorNameForegroundOnPrimary, theme.ColorNamePrimary},
			{theme.ColorNameForegroundOnSuccess, theme.ColorNameSuccess},
			{theme.ColorNameForegroundOnWarning, theme.ColorNameWarning},
			{theme.ColorNameForegroundOnError, theme.ColorNameError},
		} {
			if ratio := paletteContrast(palette[pair[0]], palette[pair[1]]); ratio < 4.5 {
				t.Errorf("%s on %s: %.2f < 4.5", pair[0], pair[1], ratio)
			}
		}
	}
}

func TestAppearanceSupportsTenSoftPalettes(t *testing.T) {
	if len(appearancePalettes) != 10 || len(appearanceThemeIDs) != 10 {
		t.Fatalf("got %d palettes and %d ids, want exactly ten", len(appearancePalettes), len(appearanceThemeIDs))
	}
	seen := map[string]bool{}
	for _, id := range appearanceThemeIDs {
		palette, ok := appearancePalettes[id]
		if !ok || palette.label == "" || seen[id] {
			t.Fatalf("invalid or duplicate theme id %q", id)
		}
		seen[id] = true
		if normalizeAppearance(id) != id {
			t.Errorf("theme %q was not normalized", id)
		}
	}
}

func TestAppearanceMigratesLegacyPreferences(t *testing.T) {
	for old, want := range map[string]string{
		"浅色": appearanceCloudGray,
		"深色": appearanceDeepSeaNight,
		"跟随系统": appearanceSystem,
	} {
		if got := normalizeAppearance(old); got != want {
			t.Errorf("normalizeAppearance(%q) = %q, want %q", old, got, want)
		}
	}
}

func TestAllSoftThemePalettesMeetSemanticContrast(t *testing.T) {
	for id, palette := range appearancePalettes {
		for _, variant := range []fyne.ThemeVariant{theme.VariantLight, theme.VariantDark} {
			colors := palette.light
			if variant == theme.VariantDark {
				colors = palette.dark
			}
			for _, fg := range []fyne.ThemeColorName{theme.ColorNameForeground, theme.ColorNameSuccess, theme.ColorNameWarning, theme.ColorNameError, theme.ColorNameHyperlink, theme.ColorNamePlaceHolder} {
				for _, bg := range []fyne.ThemeColorName{theme.ColorNameBackground, theme.ColorNameInputBackground, theme.ColorNameOverlayBackground, theme.ColorNameHeaderBackground, theme.ColorNameButton, theme.ColorNameSelection, theme.ColorNameMenuBackground, theme.ColorNameHover, theme.ColorNamePressed} {
					if ratio := paletteContrast(colors[fg], colors[bg]); ratio < 4.5 {
						t.Errorf("%s %v: %s on %s contrast %.2f < 4.5", id, variant, fg, bg, ratio)
					}
				}
			}
		}
	}
}

func TestAppearanceMigratesAndPersistsStablePreference(t *testing.T) {
	d, _ := desktop(t, "")
	d.app.Preferences().SetString(appearanceKey, "浅色")
	controls := newAppearanceControls(d.app)
	if controls.selector.Selected != appearanceCloudGray || d.app.Preferences().String(appearanceKey) != appearanceCloudGray {
		t.Fatalf("legacy preference not migrated: selected=%q stored=%q", controls.selector.Selected, d.app.Preferences().String(appearanceKey))
	}
	controls.selector.SetSelected(appearanceLavenderPurple)
	if d.app.Preferences().String(appearanceKey) != appearanceLavenderPurple {
		t.Fatalf("new theme preference not persisted: %q", d.app.Preferences().String(appearanceKey))
	}
	th, ok := d.app.Settings().Theme().(studioTheme)
	if !ok || th.mode != appearanceLavenderPurple || th.Theme == nil {
		t.Fatal("selected theme was not applied while retaining platform theme")
	}
}
