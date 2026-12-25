package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual installer against the finished archive without running its binaries.
func TestWindowsReleaseUpgrade(t *testing.T) {
	pkg := os.Getenv("S7_UPDATE_ZIP")
	if pkg == "" {
		t.Skip("set S7_UPDATE_ZIP to the absolute path of the Windows GUI ZIP")
	}
	dir := t.TempDir()
	read := func(name string) string {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	license := strings.TrimSpace(read("../../LICENSE"))
	if !strings.HasPrefix(license, "MIT License") || !strings.HasSuffix(license, "SOFTWARE.") {
		t.Fatal("invalid repository LICENSE")
	}
	exe := filepath.Join(dir, "S7AIStudio.exe")
	data := filepath.Join(dir, "data", "workspace.json")
	if err := os.Mkdir(filepath.Dir(data), 0700); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{exe: "old", data: "{}", filepath.Join(dir, "README.txt"): "legacy"} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// First upgrade a legacy directory, then repeat with the new files already present.
	for i := 1; i <= 2; i++ {
		if _, err := installZip(pkg, dir); err != nil {
			t.Fatal(err)
		}
		cleanupDir(dir)
		if info, err := os.Stat(exe); err != nil || info.Size() <= 3 {
			t.Fatalf("pass %d: executable missing or unchanged", i)
		}
		if read(data) != "{}" {
			t.Fatalf("pass %d: user data changed", i)
		}
		if !strings.Contains(read(filepath.Join(dir, "README.txt")), license) {
			t.Fatalf("pass %d: full project license missing", i)
		}
		for _, name := range []string{mainExe, "README.txt", "VERSION.txt"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, name+".old")); !os.IsNotExist(err) {
				t.Fatalf("pass %d: unexpected backup for %s: %v", i, name, err)
			}
		}
	}
}
