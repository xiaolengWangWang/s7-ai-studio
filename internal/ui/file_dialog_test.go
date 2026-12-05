package ui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

func TestPointTableDialogSizeFitsParent(t *testing.T) {
	for _, size := range []fyne.Size{fyne.NewSize(1180, 820), fyne.NewSize(878, 437), fyne.NewSize(2000, 1200)} {
		got := pointTableDialogSize(size)
		if got.Width <= 0 || got.Height <= 0 || got.Width >= size.Width || got.Height >= size.Height ||
			got.Width > 1100 || got.Height > 720 {
			t.Fatalf("dialog %v does not fit parent %v", got, size)
		}
	}
}

func TestPointTableFileFilter(t *testing.T) {
	filter := pointTableFilter{}
	for _, name := range []string{"设备点表.xlsx", "设备点表.XLSX", "点表.CsV", "点表.csv"} {
		if !filter.Matches(storage.NewFileURI(filepath.Join(t.TempDir(), name))) {
			t.Errorf("rejected %s", name)
		}
	}
	for _, name := range []string{"notes.txt", "points.xls", "points.xlsx.exe", "no-extension"} {
		if filter.Matches(storage.NewFileURI(filepath.Join(t.TempDir(), name))) {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestPointTableStartFolderFallback(t *testing.T) {
	d, _ := desktop(t, "")
	_ = d
	home := t.TempDir()
	downloads := filepath.Join(home, "Downloads")
	last := filepath.Join(home, "现场 点表")
	for _, dir := range []string{downloads, last} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ last, want string }{
		{last, last}, {filepath.Join(home, "missing"), downloads}, {"relative", downloads},
	} {
		got := pointTableStartFolder(tc.last, home)
		if got == nil || got.String() != storage.NewFileURI(tc.want).String() {
			t.Fatalf("folder %q: got %v, want %s", tc.last, got, tc.want)
		}
	}
}

func TestPointTableImportRemembersOnlySuccessfulFolder(t *testing.T) {
	d, _ := desktop(t, "")
	first, second := t.TempDir(), t.TempDir()
	read := func(dir, name, content string) fyne.URIReadCloser {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := storage.Reader(storage.NewFileURI(path))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if err := d.importPointTableReader(read(first, "点表.CSV", "address,name\nDB1.R0,温度\n")); err != nil {
		t.Fatal(err)
	}
	if got := d.app.Preferences().String(pointTableFolderKey); got != first {
		t.Fatalf("remembered %q, want %q", got, first)
	}
	if err := d.importPointTableReader(read(second, "坏表.csv", "name\ninvalid\n")); err == nil {
		t.Fatal("invalid table accepted")
	}
	if err := d.importPointTableReader(nil); err != nil {
		t.Fatal(err)
	}
	if d.app.Preferences().String(pointTableFolderKey) != first || d.pointTable.Name != "点表.CSV" {
		t.Fatal("failed or cancelled import changed state")
	}
}
