package recorder

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// Run the same storage contract under cgo and !cgo.
func TestDriverConnectionContract(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contract.sqlite3")
	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for query, want := range map[string]int{
		"PRAGMA foreign_keys": 1,
		"PRAGMA busy_timeout": 5000,
		"PRAGMA synchronous": 1,
	} {
		var got int
		if err := db.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d, err=%v", query, got, want, err)
		}
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal mode %q, %v", mode, err)
	}
	if _, err := db.Exec("CREATE TABLE contract (value INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO contract VALUES (42)"); err != nil {
		t.Fatal(err)
	}
	ro, err := sql.Open(driverName, readDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	var got int
	if err := ro.QueryRow("SELECT value FROM contract").Scan(&got); err != nil || got != 42 {
		t.Fatalf("read-only value %d, %v", got, err)
	}
	var queryOnly int
	if err := ro.QueryRow("PRAGMA query_only").Scan(&queryOnly); err != nil || queryOnly != 0 {
		t.Fatalf("query_only = %d, want 0; mode=ro enforces read-only while allowing VACUUM INTO, err=%v", queryOnly, err)
	}
	if _, err := ro.Exec("INSERT INTO contract VALUES (43)"); err == nil {
		t.Fatal("read-only connection accepted write")
	}
}
