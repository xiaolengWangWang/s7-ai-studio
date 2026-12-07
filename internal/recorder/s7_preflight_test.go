package recorder

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestProductionRejectsRenamedLegacyDatabase(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "legacy.sqlite3")
	r, err := Open(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(old)
	if err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, "s7-v1600-"+today()+"-001.sqlite3")
	if err := os.WriteFile(newPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	r, err = OpenV16Daily(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Path() == newPath {
		r.Close()
		t.Fatal("renamed legacy volume opened")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	assertRejectedVolumePreserved(t, newPath, data)
}

func TestInterruptedInitializationReservesSuccessor(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s7-v1600-"+today()+"-001.sqlite3")
	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := OpenV16Daily(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Path() == path {
		r.Close()
		t.Fatal("incomplete volume reopened")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	assertRejectedVolumePreserved(t, path, before)
}

func assertRejectedVolumePreserved(t *testing.T, path string, before []byte) {
	t.Helper()
	waitForArchiveIdle(t, filepath.Dir(path))
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rejected volume changed: %v", err)
	}
	for _, artifact := range []string{path + ".gz", aiDiagnosticPath(path), archiveMarkerPath(path)} {
		if _, err := os.Lstat(artifact); !os.IsNotExist(err) {
			t.Fatalf("rejected volume produced maintenance artifact %s: %v", artifact, err)
		}
	}
}

func TestPruningSkipsArchiveForRejectedSource(t *testing.T) {
	dir := t.TempDir()
	r := &Recorder{root: filepath.Join(dir, "s7-v1600.sqlite3"), daily: true}
	source := func(sequence int) string {
		return filepath.Join(dir, fmt.Sprintf("s7-v1600-%s-%03d.sqlite3", today(), sequence))
	}
	if err := os.WriteFile(source(1), []byte("invalid SQLite source"), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 12; i++ {
		if err := os.WriteFile(source(i)+".gz", []byte("archive fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.pruneArchives(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source(1) + ".gz"); err != nil {
		t.Fatalf("rejected volume companion archive was removed: %v", err)
	}
	if _, err := os.Stat(source(2) + ".gz"); !os.IsNotExist(err) {
		t.Fatalf("oldest eligible archive was not pruned: %v", err)
	}
}
