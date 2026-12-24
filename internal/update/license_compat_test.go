package update

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func createTestZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallZipAllowsAndCleansStandaloneLicense(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, mainExe), []byte("old exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("old license"), 0o644); err != nil {
		t.Fatal(err)
	}

	pkg := filepath.Join(t.TempDir(), "s7-license-ok.zip")
	createTestZip(t, pkg, map[string]string{
		"S7AIStudio-1.6.6-Windows-x64/":            "",
		"S7AIStudio-1.6.6-Windows-x64/" + mainExe:  "new exe",
		"S7AIStudio-1.6.6-Windows-x64/README.txt":  "new readme",
		"S7AIStudio-1.6.6-Windows-x64/VERSION.txt": "1.6.6",
		"S7AIStudio-1.6.6-Windows-x64/LICENSE":     "MIT License",
	})

	if _, err := installZip(pkg, dir); err != nil {
		t.Fatalf("installZip rejected archive with standalone LICENSE: %v", err)
	}
	if got := readTestFile(t, filepath.Join(dir, "LICENSE")); got != "MIT License" {
		t.Fatalf("LICENSE content = %q, want %q", got, "MIT License")
	}
	if got := readTestFile(t, filepath.Join(dir, "LICENSE"+oldSuffix)); got != "old license" {
		t.Fatalf("LICENSE backup = %q, want %q", got, "old license")
	}

	cleanupDir(dir)
	if _, err := os.Stat(filepath.Join(dir, "LICENSE"+oldSuffix)); !os.IsNotExist(err) {
		t.Fatalf("LICENSE backup was not cleaned up: %v", err)
	}
	if got := readTestFile(t, filepath.Join(dir, "LICENSE")); got != "MIT License" {
		t.Fatalf("cleanup modified LICENSE: %q", got)
	}

	bad := filepath.Join(t.TempDir(), "bad.zip")
	createTestZip(t, bad, map[string]string{
		"S7AIStudio-1.6.6-Windows-x64/" + mainExe:     "new exe",
		"S7AIStudio-1.6.6-Windows-x64/LICENSE":        "MIT License",
		"S7AIStudio-1.6.6-Windows-x64/workspace.json": "unexpected",
	})
	if _, err := installZip(bad, t.TempDir()); err == nil {
		t.Fatal("archive with disallowed file was accepted")
	}
}
