package ui

import (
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
		if mode == appearanceDark && th.Color(theme.ColorNameBackground, theme.VariantLight) != th.Theme.Color(theme.ColorNameBackground, theme.VariantDark) {
			t.Fatal("dark theme did not override light variant")
		}
		if mode == appearanceLight && th.Color(theme.ColorNameBackground, theme.VariantDark) != th.Theme.Color(theme.ColorNameBackground, theme.VariantLight) {
			t.Fatal("light theme did not override dark variant")
		}
	}
}

func TestResultSummaryDistinguishesQuality(t *testing.T) {
	results := []device.ReadResult{{Quality: "GOOD"}, {Quality: "BAD"}, {Quality: "UNKNOWN"}}
	if got := resultQualitySummary(results); got != "点位 3 · 正常 1 · 异常 1 · 未知 1" {
		t.Fatal(got)
	}
}

func TestWorkspaceAppearanceSnapshots(t *testing.T) {
	d, _ := desktop(t, "")
	d.Window().Resize(fyne.NewSize(1180, 820))
	d.Window().Canvas().Content().Resize(fyne.NewSize(1180, 820))
	dir := os.Getenv("S7_AI_SNAPSHOT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, name string }{{appearanceLight, "workspace-light"}, {appearanceDark, "workspace-dark"}} {
		d.appearance.selector.SetSelected(tc.mode)
		save := func(name string) {
			t.Helper()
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
		save(tc.name)
	}
}
