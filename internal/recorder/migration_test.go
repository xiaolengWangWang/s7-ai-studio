package recorder

import (
	"context"
	"bytes"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func migrationDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestConcurrentMigrationsPreserveLegacyRows(t *testing.T) {
	// Separate connections model independent instances upgrading the same file.
	// Start them together on fresh old schemas so neither can rely on an earlier
	// instance having already added the compression columns.
	for attempt := 0; attempt < 5; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "legacy.sqlite3")
			db := migrationDatabase(t, path)
			legacy := strings.ReplaceAll(schema, "\traw_codec  INTEGER NOT NULL DEFAULT 0,\n", "")
			legacy = strings.ReplaceAll(legacy, "\tdata_codec INTEGER NOT NULL DEFAULT 0,\n", "")
			if _, err := db.Exec(legacy); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO sessions(id,session_uid,started_at,ended_at,protocol,target,window) VALUES(1,'legacy-1',1,NULL,'MODBUS_TCP','legacy',1);
				INSERT INTO packets(session_id,time,request_id,direction,protocol,slave,tx_id,function,address,count,raw,status,rtt_us)
				VALUES(1,1,1,'TX','MODBUS_TCP',1,0,3,0,1,x'0103','SENT',0);
				INSERT INTO events(session_id,time,kind,detail,analysis,tx)
				VALUES(1,1,'READ_FAIL','旧说明','旧分析',x'0103')`); err != nil {
				t.Fatal(err)
			}
			const instances = 12
			connections := make([]*sql.DB, instances)
			for i := range connections {
				connections[i] = migrationDatabase(t, path)
			}
			start := make(chan struct{})
			errs := make(chan error, instances)
			var ready, finished sync.WaitGroup
			ready.Add(instances)
			finished.Add(instances)
			for _, connection := range connections {
				go func() {
					defer finished.Done()
					ready.Done()
					<-start
					errs <- migrate(connection)
				}()
			}
			ready.Wait()
			close(start)
			finished.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Errorf("concurrent migration failed: %v", err)
				}
			}
			var raw, tx []byte
			var detail, analysis string
			var packetCodec, eventCodec int
			if err := db.QueryRow("SELECT raw, raw_codec FROM packets WHERE session_id = 1").Scan(&raw, &packetCodec); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow("SELECT detail, analysis, tx, data_codec FROM events WHERE session_id = 1").Scan(&detail, &analysis, &tx, &eventCodec); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, []byte{1, 3}) || !bytes.Equal(tx, []byte{1, 3}) || detail != "旧说明" || analysis != "旧分析" || packetCodec != 0 || eventCodec != 0 {
				t.Fatal("migration changed legacy rows or their plain codec defaults")
			}
		})
	}
}

func TestMigrationFailureRollsBackAddedColumns(t *testing.T) {
	db := migrationDatabase(t, filepath.Join(t.TempDir(), "invalid.sqlite3"))
	// A damaged predecessor has events but no packets table. Migrating events
	// succeeds first; the later failure must not leave those additions behind.
	if _, err := db.Exec(`CREATE TABLE events (
		id INTEGER PRIMARY KEY, session_id INTEGER NOT NULL, time INTEGER NOT NULL,
		kind TEXT NOT NULL, detail TEXT NOT NULL);
		INSERT INTO events VALUES(1,1,1,'READ_FAIL','原始记录')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err == nil {
		t.Fatal("missing packets table must fail migration")
	}
	columns, err := databaseColumns(db, "events")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"window", "analysis", "tx", "rx", "data_codec"} {
		if columns[name] {
			t.Errorf("failed migration left added column %s", name)
		}
	}
	var detail string
	if err := db.QueryRow("SELECT detail FROM events WHERE id = 1").Scan(&detail); err != nil || detail != "原始记录" {
		t.Fatalf("failed migration changed existing data: %q, %v", detail, err)
	}
}

func TestFTSMigrationRebuildsLegacyEventsAndMaintainsIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-fts.sqlite3")
	db := migrationDatabase(t, path)
	legacySchema := strings.Replace(schema, "content='events', content_rowid='id'", "content=''", 1)
	if _, err := db.Exec(legacySchema); err != nil { t.Fatal(err) }
	if _, err := db.Exec(`
		INSERT INTO sessions(id,session_uid,started_at,protocol,target,window)
		VALUES(1,'legacy-fts-session',1,'MODBUS_TCP','legacy-target',1);
		INSERT INTO events(session_id,time,kind,detail)
		VALUES(1,1000,'READ_FAIL','legacyftstoken 历史日志legacyftstoken');
	`); err != nil { t.Fatal(err) }
	if err := db.Close(); err != nil { t.Fatal(err) }

	r, err := Open(path)
	if err != nil { t.Fatal(err) }
	defer r.Close()
	found, err := r.SearchEventsFTS(context.Background(), 1, "legacyftstoken", 10)
	if err != nil || len(found) != 1 || found[0].Detail != "legacyftstoken 历史日志legacyftstoken" {
		var eventsCount, ftsCount int
		_ = r.db.QueryRow("SELECT COUNT(*) FROM events").Scan(&eventsCount)
		_ = r.db.QueryRow("SELECT COUNT(*) FROM events_fts").Scan(&ftsCount)
		var ftsDDL string
		_ = r.db.QueryRow("SELECT sql FROM sqlite_master WHERE name='events_fts'").Scan(&ftsDDL)
		t.Fatalf("legacy events were not rebuilt into FTS: found=%+v err=%v events=%d fts=%d ddl=%s", found, err, eventsCount, ftsCount, ftsDDL)
	}
	if err := r.Log(1, Event{Time: time.UnixMilli(2000), Kind: EventReadFail, Detail: "triggerftstoken 新增triggerftstoken关键字"}); err != nil { t.Fatal(err) }
	found, err = r.SearchEventsFTS(context.Background(), 1, "triggerftstoken", 10)
	if err != nil || len(found) != 1 { t.Fatalf("FTS insert trigger failed: %+v %v", found, err) }
	if err := r.Prune(time.UnixMilli(10_000)); err != nil { t.Fatal(err) }
	found, err = r.SearchEventsFTS(context.Background(), 1, "triggerftstoken", 10)
	if err != nil || len(found) != 0 { t.Fatalf("FTS delete trigger left stale rows: %+v %v", found, err) }
}

func TestMigrationMakesLegacyRTTNullable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-rtt.sqlite3")
	db := migrationDatabase(t, path)
	legacySchema := strings.Replace(schema, "rtt_us     INTEGER CHECK (rtt_us >= 0)", "rtt_us     INTEGER NOT NULL", 1)
	if _, err := db.Exec(legacySchema); err != nil { t.Fatal(err) }
	if _, err := db.Exec(`
		INSERT INTO sessions(id,session_uid,started_at,protocol,target,window) VALUES(1,'legacy-rtt-session',1,'MODBUS_TCP','legacy-target',1);
		INSERT INTO packets(session_id,time,request_id,direction,protocol,slave,tx_id,function,address,count,status,rtt_us)
		VALUES(1,1000,1,'RX','MODBUS_TCP',1,1,3,10,2,'SUCCESS',0),(1,2000,2,'RX','MODBUS_TCP',1,1,3,10,2,'SUCCESS',125);
	`); err != nil { t.Fatal(err) }
	if err := db.Close(); err != nil { t.Fatal(err) }
	r, err := Open(path); if err != nil { t.Fatal(err) }; defer r.Close()
	var required int
	rows, err := r.db.Query("PRAGMA table_info(packets)"); if err != nil { t.Fatal(err) }
	for rows.Next() {
		var cid, notnull, pk int; var name, typ string; var dflt sql.NullString
		if err := rows.Scan(&cid,&name,&typ,&notnull,&dflt,&pk); err != nil { t.Fatal(err) }
		if name == "rtt_us" { required = notnull }
	}
	rows.Close()
	if required != 0 { t.Fatal("rtt_us remains NOT NULL after migration") }
	var missing, measured sql.NullInt64
	if err := r.db.QueryRow("SELECT rtt_us FROM packets WHERE request_id=1").Scan(&missing); err != nil { t.Fatal(err) }
	if err := r.db.QueryRow("SELECT rtt_us FROM packets WHERE request_id=2").Scan(&measured); err != nil { t.Fatal(err) }
	if missing.Valid || !measured.Valid || measured.Int64 != 125 { t.Fatalf("legacy RTT migration: missing=%+v measured=%+v", missing, measured) }
}
