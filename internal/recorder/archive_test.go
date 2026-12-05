package recorder

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"s7-ai-studio/internal/device"
)

func TestCheckpointWALRefusesArchiveWhileReaderHoldsSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkpoint.sqlite3")
	r, err := Open(path)
	if err != nil { t.Fatal(err) }
	id, err := r.StartSession(device.ProtocolS7TCP, "plc:102", 1)
	if err != nil { t.Fatal(err) }
	reader, err := sql.Open(driverName, readDSN(path))
	if err != nil { t.Fatal(err) }
	reader.SetMaxOpenConns(1)
	tx, err := reader.Begin()
	if err != nil { t.Fatal(err) }
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM events").Scan(&count); err != nil { t.Fatal(err) }
	if err := r.Log(id, Event{Time: time.Now(), Kind: EventReadFail, Detail: "checkpoint busy test"}); err != nil { t.Fatal(err) }
	if err := checkpointWAL(r.db); err == nil {
		t.Fatal("checkpoint must report busy while an older reader snapshot is active")
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := reader.Close(); err != nil { t.Fatal(err) }
	if err := checkpointWAL(r.db); err != nil { t.Fatalf("checkpoint should succeed after reader closes: %v", err) }
	if err := r.Close(); err != nil { t.Fatal(err) }
}

func TestGzipDatabaseRefreshesStaleArchiveAndVerifiesSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.sqlite3")
	r, err := Open(path)
	if err != nil { t.Fatal(err) }
	id, err := r.StartSession(device.ProtocolS7TCP, "plc:102", 1)
	if err != nil { t.Fatal(err) }
	if err := r.Log(id, Event{Time: time.Now(), Kind: EventReadFail, Detail: "first archive version"}); err != nil { t.Fatal(err) }
	if err := r.Close(); err != nil { t.Fatal(err) }
	archive := path + ".gz"
	if err := gzipDatabase(path, archive); err != nil { t.Fatal(err) }
	first, err := fileSHA256(path)
	if err != nil { t.Fatal(err) }
	archived, err := validateGzipDatabase(archive)
	if err != nil || archived != first { t.Fatalf("first archive checksum mismatch: %v", err) }

	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil { t.Fatal(err) }
	if _, err := db.Exec("INSERT INTO events(session_id,time,kind,detail) VALUES(?,?,?,?)", id, time.Now().UnixMilli(), EventReadFail, "second archive version"); err != nil { t.Fatal(err) }
	if err := checkpointWAL(db); err != nil { t.Fatal(err) }
	if err := db.Close(); err != nil { t.Fatal(err) }
	second, err := fileSHA256(path)
	if err != nil { t.Fatal(err) }
	if second == first { t.Fatal("test source database did not change") }
	if err := gzipDatabase(path, archive); err != nil { t.Fatal(err) }
	archived, err = validateGzipDatabase(archive)
	if err != nil || archived != second { t.Fatalf("stale archive was not replaced with matching source SHA-256: %v", err) }
}
