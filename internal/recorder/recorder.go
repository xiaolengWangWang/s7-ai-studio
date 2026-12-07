// Package recorder 是 Packet Recorder 的 SQLite 一侧：把每次连接（会话）和全部收发记录存进本机数据库，
// 供事后查看（设计文档 14.3）。表里的 status、protocol 取值与 device.Status、device.Protocol 一致。
package recorder

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"runtime"
	"path/filepath"
	"strings"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"s7-ai-studio/internal/device"
)

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
	id         INTEGER PRIMARY KEY,
	session_uid TEXT NOT NULL DEFAULT '',
	started_at INTEGER NOT NULL, -- Unix 毫秒
	ended_at   INTEGER,          -- 断开时间；NULL 表示没有正常断开
	protocol   TEXT    NOT NULL, -- MODBUS_TCP、RTU_OVER_TCP、ASCII_OVER_TCP、MODBUS_RTU、MODBUS_ASCII
	target     TEXT    NOT NULL, -- IP:端口，或串口和参数
	window     INTEGER NOT NULL  -- 主窗口编号
);
CREATE TABLE IF NOT EXISTS packets (
	id         INTEGER PRIMARY KEY,
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	time       INTEGER NOT NULL, -- Unix 微秒
	request_id INTEGER NOT NULL, -- 同一请求的 TX 行和结果行相同
	direction  TEXT    NOT NULL, -- TX / RX
	protocol   TEXT    NOT NULL,
	slave      INTEGER NOT NULL,
	tx_id      INTEGER NOT NULL, -- 仅 Modbus TCP
	function   INTEGER NOT NULL,
	address    INTEGER NOT NULL,
	count      INTEGER NOT NULL,
	raw        BLOB,             -- 超时等没有收到字节的结果行为空
	raw_codec  INTEGER NOT NULL DEFAULT 0,
	status     TEXT    NOT NULL, -- SENT、SUCCESS、TIMEOUT、EXCEPTION、CRC_ERROR、LATE_RESPONSE ……
	rtt_us     INTEGER CHECK (rtt_us >= 0), -- NULL=未测量，0=实测 0 µs
	connection_id TEXT NOT NULL DEFAULT '',
	operation TEXT NOT NULL DEFAULT '',
	metadata TEXT NOT NULL DEFAULT '',
	error      TEXT
);
CREATE TABLE IF NOT EXISTS events (
	id         INTEGER PRIMARY KEY,
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	time       INTEGER NOT NULL, -- Unix 毫秒
	kind       TEXT    NOT NULL, -- CONNECT_FAIL、READ_FAIL、READ_OK、DISCONNECT、RECONNECT
	detail     TEXT    NOT NULL, -- 一行结论
	window     INTEGER NOT NULL DEFAULT 0,  -- 读取窗口编号，与连接有关的为 0
	analysis   TEXT    NOT NULL DEFAULT '', -- 原因分析和原始报文的逐字段解析
	tx         BLOB,                        -- 出错请求的原始报文
	data_codec INTEGER NOT NULL DEFAULT 0,
	rx         BLOB                         -- 收到的原始响应，超时为空
);
CREATE TABLE IF NOT EXISTS packet_payloads (
	packet_id INTEGER PRIMARY KEY REFERENCES packets(id) ON DELETE CASCADE,
	raw_bytes BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS event_payloads (
	event_id INTEGER PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
	tx_bytes BLOB,
	rx_bytes BLOB
);
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	applied_at INTEGER NOT NULL
);
CREATE VIRTUAL TABLE IF NOT EXISTS events_fts USING fts5(detail, content='events', content_rowid='id', tokenize='unicode61');
CREATE INDEX IF NOT EXISTS sessions_recent ON sessions(started_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS packets_session ON packets(session_id, id);
CREATE INDEX IF NOT EXISTS packets_time ON packets(time);
CREATE INDEX IF NOT EXISTS packets_session_status ON packets(session_id, status, id DESC) WHERE status NOT IN ('SENT','SUCCESS');
CREATE INDEX IF NOT EXISTS events_session ON events(session_id, id);
`

type item struct {
	session int64
	p       device.Event
}

// ErrClosed indicates a synchronous write attempted after recording stopped.
var (
	ErrClosed = errors.New("报文记录已关闭")
	ErrQueueFull = errors.New("报文记录缓冲区已满")
	ErrWriteFailed = errors.New("报文记录写入失败，已停止接收新数据")
)

// Recorder 写入是异步的：Record 只把记录放进缓冲，后台每 150 ms 或满 100 条批量写一次事务，
// 磁盘再慢也不拖慢通信。缓冲满时丢弃并计数（Dropped）。
type Recorder struct {
	db        *sql.DB // single-connection writer pool
	readDB    *sql.DB // bounded read-only pool; nil only in focused package tests
	writeMu   sync.Mutex // serializes the writer goroutine and synchronous writes
	dbMu      sync.RWMutex // protects pool swaps and keeps in-flight readers alive
	root      string
	path      string
	daily     bool                    // 按天分文件，见 OpenDaily
	sessions  map[int64]sessionRecord // metadata for queued packets across file boundaries
	mu        sync.RWMutex            // 保护 closed，Close 之后的 Record 直接丢弃
	closed    bool
	ch        chan item
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
	writeErr  error        // only the writer sets this; Close reads it after done
	maintenanceErr error  // archive/checkpoint failures are visible through Health
	failedBatch []item    // confirmed-uncommitted records retained for recovery/inspection
	registered bool        // root writer registry membership
	Accepted atomic.Int64
	Committed atomic.Int64
	RejectedFull atomic.Int64
	RejectedClosed atomic.Int64
	Uncommitted atomic.Int64
	Dropped   atomic.Int64 // compatibility aggregate: rejected + uncommitted records
	running   sync.Map     // 本进程里开始了、还没结束的会话 ID
}

// DefaultPath 返回本机数据库位置：macOS 为 ~/Library/Application Support/S7AIStudio/packets.db，
// Windows 为 %AppData%\S7AIStudio\packets.db。写满后使用同目录下的编号文件。
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "S7AIStudio")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "packets.db"), nil
}

// Open 打开（不存在时创建）数据库。WAL 模式，多个进程可以同时写。
func Open(path string) (*Recorder, error) { return open(path, false, 4096) }

// OpenDaily 在 dir 下按天记录：packets-YYYYMMDD-001.sqlite3，单个文件写满 50 MB 换下一个编号，
// 过了零点换新日期的文件。表结构与 Open 相同，桌面版历史报文用“打开文件…”按路径只读查看这些文件。
func OpenDaily(dir string) (*Recorder, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return open(filepath.Join(dir, "packets.sqlite3"), true, 4096)
}

// OpenV16Daily keeps new production recordings in a distinct file family.
// Older packets-*.sqlite3 files are not enumerated, rotated, or migrated.
// Explicit legacy Open/OpenDaily remain for existing tools and tests.
func OpenV16Daily(dir string) (*Recorder, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return open(filepath.Join(dir, "s7-v1600.sqlite3"), true, 4096)
}

func open(path string, daily bool, buffer int) (*Recorder, error) {
	r := &Recorder{root: path, path: path, daily: daily, sessions: make(map[int64]sessionRecord), ch: make(chan item, buffer), done: make(chan struct{})}
	files, err := r.Files()
	if err != nil {
		return nil, err
	}
	if len(files) > 0 {
		latest := files[len(files)-1]
		if strings.HasSuffix(latest, ".gz") || archiveInProgress(latest) {
			r.path, err = r.reserveFile()
			if err != nil { return nil, fmt.Errorf("创建报文数据库失败：%w", err) }
		} else { r.path = latest }
	} else if archiveInProgress(r.root) {
		// The root volume is being compressed by a background worker. Start a
		// successor instead of reopening the source while it is being archived.
		r.path, err = r.reserveFile()
		if err != nil { return nil, fmt.Errorf("创建报文数据库失败：%w", err) }
	}
	if daily && (len(files) == 0 || r.fileDay(r.path) != today()) {
		if r.path, err = r.reserveFile(); err != nil {
			return nil, fmt.Errorf("创建报文数据库失败：%w", err)
		}
	}
	r.db, r.readDB, err = openDatabasePools(r.path)
	if errors.Is(err, errSizeLimit) || isFull(err) || (daily && isV16Volume(r.path) && errors.Is(err,ErrS7VolumeFormat)) {
		// Schema upgrades may need more pages than the archive has left.
		// Preserve its rows and initialize a successor under the same limit.
		// A malformed or interrupted v1.6 volume is also preserved, never migrated.
		if r.path, err = r.reserveFile(); err == nil {
			r.db, r.readDB, err = openDatabasePools(r.path)
		}
	}
	if err != nil {
		if r.readDB != nil { _ = r.readDB.Close() }
		if r.db != nil { _ = r.db.Close() }
		return nil, fmt.Errorf("打开报文数据库 %s 失败：%w", path, err)
	}
	registerRecorder(r.root)
	r.registered = true
	go r.loop()
	return r, nil
}

var errSizeLimit = errors.New("报文数据库超过 50 MB 页数上限")

func openDatabase(path string) (*sql.DB, error) {
	if isV16Volume(path) {
		if err:=preflightS7Volume(path, true);err!=nil{return nil,err}
	}
	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil {
		return nil, err
	}
	// max_page_count is connection-local; keep the configured connection alive.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	var size, pages, allowed, actual int64
	err = db.QueryRow("PRAGMA page_size").Scan(&size)
	if err == nil {
		err = db.QueryRow("PRAGMA page_count").Scan(&pages)
	}
	if err == nil {
		allowed = MaxFileBytes / size
		if pages > allowed {
			err = errSizeLimit
		} else {
			// Set the cap before CREATE INDEX or migrations can grow an old file.
			err = db.QueryRow(fmt.Sprintf("PRAGMA max_page_count = %d", allowed)).Scan(&actual)
			if err == nil && actual > allowed {
				// SQLite cannot lower the cap below the current page count. A
				// concurrent connection may have grown the file since our check.
				err = errSizeLimit
			}
		}
	}
	if err == nil {
		_, err = db.Exec(schema)
	}
	if err == nil {
		err = migrate(db)
	}
	if err == nil { err = createViews(db) }
	if err == nil && isV16Volume(path) { _, err = db.Exec(s7DetailsSchema) }
	if err == nil {
		_, err = db.Exec("PRAGMA journal_size_limit = 0")
	}
	if err != nil {
		if db != nil {
			db.Close()
		}
		return nil, fmt.Errorf("打开报文数据库 %s 失败：%w", path, err)
	}
	return db, nil
}

// openDatabasePools keeps writes on one connection and serves concurrent UI
// queries from a bounded read-only pool. All connection-local PRAGMAs live in
// their DSNs so newly opened pooled connections inherit the same settings.
func openDatabasePools(path string) (*sql.DB, *sql.DB, error) {
	write, err := openDatabase(path)
	if err != nil { return nil, nil, err }
	read, err := openReadPool(path)
	if err != nil { _ = write.Close(); return nil, nil, err }
	return write, read, nil
}

func openReadPool(path string) (*sql.DB, error) {
	db, err := sql.Open(driverName, readDSN(path))
	if err != nil { return nil, err }
	maxOpen := min(4, max(1, runtime.NumCPU()))
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(min(2, maxOpen))
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.Ping(); err != nil { _ = db.Close(); return nil, err }
	return db, nil
}

func (r *Recorder) reader() *sql.DB {
	if r.readDB != nil { return r.readDB }
	return r.db
}

// PoolStats exposes pool pressure for the diagnostics panel.
func (r *Recorder) PoolStats() (write, read sql.DBStats) {
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	if r.db != nil { write = r.db.Stats() }
	if db := r.reader(); db != nil { read = db.Stats() }
	return write, read
}

// migrate 串行升级旧库的日志、连接标识和压缩标记列，失败时整次回滚。
func createViews(db *sql.DB) error {
	const views = `
DROP VIEW IF EXISTS v_session_stats;
CREATE UNIQUE INDEX IF NOT EXISTS sessions_uid ON sessions(session_uid) WHERE session_uid <> '';
CREATE VIEW IF NOT EXISTS v_events_readable AS
SELECT e.id, e.session_id, s.session_uid, s.protocol, s.target, e.time, e.kind, e.detail, e.window, e.analysis,
       COALESCE(hex(ep.tx_bytes), hex(e.tx), '') AS tx_hex,
       COALESCE(hex(ep.rx_bytes), hex(e.rx), '') AS rx_hex, e.data_codec
FROM events e JOIN sessions s ON s.id=e.session_id
LEFT JOIN event_payloads ep ON ep.event_id=e.id;
CREATE VIEW IF NOT EXISTS v_session_stats AS
SELECT s.id AS session_id, s.session_uid, s.protocol, s.target, s.started_at, s.ended_at,
       COUNT(p.id) AS total_frames,
       SUM(CASE WHEN p.status NOT IN ('SENT','SUCCESS') THEN 1 ELSE 0 END) AS error_frames,
       AVG(p.rtt_us) AS avg_rtt_us,
       MAX(p.rtt_us) AS max_rtt_us,
       AVG(p.rtt_us)/1000.0 AS avg_rtt_ms,
       MAX(p.rtt_us)/1000.0 AS max_rtt_ms
FROM sessions s LEFT JOIN packets p ON p.session_id=s.id AND p.direction='RX'
GROUP BY s.id;
CREATE VIEW IF NOT EXISTS v_recent_errors AS
SELECT p.id, s.session_uid, s.protocol, s.target, p.time, p.direction, p.status, p.operation, p.error
FROM packets p JOIN sessions s ON s.id=p.session_id
WHERE p.status NOT IN ('SENT','SUCCESS') ORDER BY p.id DESC LIMIT 500;
`
	_, err := db.Exec(views)
	return err
}
func migrateNullableRTT(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `PRAGMA table_info(packets)`)
	if err != nil { return err }
	notNull := false
	for rows.Next() {
		var cid, required, primary int
		var name, typ string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &required, &defaultValue, &primary); err != nil { rows.Close(); return err }
		if name == "rtt_us" { notNull = required != 0 }
	}
	if err := rows.Err(); err != nil { rows.Close(); return err }
	if err := rows.Close(); err != nil { return err }
	if !notNull { return nil }
	// Legacy zero represented "not measured" in the old statistics view.
	statements := []string{
		`CREATE TEMP TABLE packet_payloads_rtt_migration AS SELECT packet_id, raw_bytes FROM packet_payloads`,
		`DROP TABLE packet_payloads`,
		`ALTER TABLE packets RENAME TO packets_rtt_legacy`,
		`CREATE TABLE packets (
			id INTEGER PRIMARY KEY, session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
			time INTEGER NOT NULL, request_id INTEGER NOT NULL, direction TEXT NOT NULL, protocol TEXT NOT NULL,
			slave INTEGER NOT NULL, tx_id INTEGER NOT NULL, function INTEGER NOT NULL, address INTEGER NOT NULL,
			count INTEGER NOT NULL, raw BLOB, raw_codec INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL,
			rtt_us INTEGER CHECK (rtt_us >= 0), error TEXT, connection_id TEXT NOT NULL DEFAULT '',
			operation TEXT NOT NULL DEFAULT '', metadata TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO packets(id,session_id,time,request_id,direction,protocol,slave,tx_id,function,address,count,raw,raw_codec,status,rtt_us,error,connection_id,operation,metadata)
			SELECT id,session_id,time,request_id,direction,protocol,slave,tx_id,function,address,count,raw,raw_codec,status,NULLIF(rtt_us,0),error,connection_id,operation,metadata FROM packets_rtt_legacy`,
		`DROP TABLE packets_rtt_legacy`,
		`CREATE TABLE packet_payloads (packet_id INTEGER PRIMARY KEY REFERENCES packets(id) ON DELETE CASCADE, raw_bytes BLOB NOT NULL)`,
		`INSERT INTO packet_payloads(packet_id,raw_bytes) SELECT packet_id,raw_bytes FROM packet_payloads_rtt_migration`,
		`DROP TABLE packet_payloads_rtt_migration`,
		`CREATE INDEX packets_session ON packets(session_id,id)`,
		`CREATE INDEX packets_time ON packets(time)`,
		`CREATE INDEX packets_session_status ON packets(session_id,status,id DESC) WHERE status NOT IN ('SENT','SUCCESS')`,
	}
	for _, statement := range statements { if _, err := conn.ExecContext(ctx, statement); err != nil { return err } }
	check, err := conn.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil { return err }
	if check.Next() {
		var table, parent string; var rowid sql.NullInt64; var fkid int
		_ = check.Scan(&table, &rowid, &parent, &fkid); check.Close()
		return fmt.Errorf("RTT 迁移后外键检查失败：table=%s rowid=%v parent=%s fk=%d", table, rowid, parent, fkid)
	}
	if err := check.Err(); err != nil { check.Close(); return err }
	return check.Close()
}

func migrate(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// Foreign-key mode is connection-local and must be disabled before BEGIN
	// while rebuilding packets and its payload child table.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil { return err }
	defer conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
	// Take SQLite's write lock before checking columns: other instances wait,
	// then see the committed schema instead of racing to add the same column.
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, "ROLLBACK")
	query := func(statement string, args ...any) (*sql.Rows, error) {
		return conn.QueryContext(ctx, statement, args...)
	}
	have := make(map[string]map[string]bool)
	for _, c := range []struct{ table, name, def string }{
		{"events", "window", "INTEGER NOT NULL DEFAULT 0"},
		{"events", "analysis", "TEXT NOT NULL DEFAULT ''"},
		{"events", "tx", "BLOB"}, {"events", "rx", "BLOB"},
		{"events", "data_codec", "INTEGER NOT NULL DEFAULT 0"},
		{"packets", "connection_id", "TEXT NOT NULL DEFAULT ''"},
		{"packets", "raw_codec", "INTEGER NOT NULL DEFAULT 0"},
		{"packets", "operation", "TEXT NOT NULL DEFAULT ''"},
		{"packets", "metadata", "TEXT NOT NULL DEFAULT ''"},
		{"sessions", "session_uid", "TEXT NOT NULL DEFAULT ''"},
	} {
		if have[c.table] == nil {
			columns, err := queryColumns(query, c.table)
			if err != nil {
				return err
			}
			have[c.table] = columns
		}
		if !have[c.table][c.name] {
			if _, err := conn.ExecContext(ctx, `ALTER TABLE `+c.table+` ADD COLUMN `+c.name+` `+c.def); err != nil {
				return err
			}
			have[c.table][c.name] = true
		}
	}
	if _, err := conn.ExecContext(ctx, `UPDATE sessions SET session_uid = 'legacy-' || id WHERE session_uid = ''`); err != nil { return err }
	if err := migrateNullableRTT(ctx, conn); err != nil { return err }

	// Upgrade legacy contentless FTS to an external-content index and rebuild it
	// from existing events. This keeps historical logs searchable after upgrade.
	var ftsDDL string
	if err := conn.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type='table' AND name='events_fts'`).Scan(&ftsDDL); err != nil { return err }
	if !strings.Contains(strings.ToLower(ftsDDL), "content='events'") {
		if _, err := conn.ExecContext(ctx, `DROP TABLE IF EXISTS events_fts`); err != nil { return err }
		if _, err := conn.ExecContext(ctx, `CREATE VIRTUAL TABLE events_fts USING fts5(detail, content='events', content_rowid='id', tokenize='unicode61')`); err != nil { return err }
		if _, err := conn.ExecContext(ctx, `INSERT INTO events_fts(rowid, detail) SELECT id, detail FROM events WHERE detail <> ''`); err != nil { return err }
	}
	if _, err := conn.ExecContext(ctx, `
		CREATE TRIGGER IF NOT EXISTS trg_events_fts_ai AFTER INSERT ON events BEGIN
			INSERT INTO events_fts(rowid, detail) VALUES (new.id, new.detail);
		END;
		CREATE TRIGGER IF NOT EXISTS trg_events_fts_ad AFTER DELETE ON events BEGIN
			INSERT INTO events_fts(events_fts, rowid, detail) VALUES ('delete', old.id, old.detail);
		END;
		CREATE TRIGGER IF NOT EXISTS trg_events_fts_au AFTER UPDATE OF detail ON events BEGIN
			INSERT INTO events_fts(events_fts, rowid, detail) VALUES ('delete', old.id, old.detail);
			INSERT INTO events_fts(rowid, detail) VALUES (new.id, new.detail);
		END;
	`); err != nil { return err }
	if _, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(1, CAST(strftime('%s','now') AS INTEGER)*1000)`); err != nil { return err }
	if _, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(2, CAST(strftime('%s','now') AS INTEGER)*1000)`); err != nil { return err }
	if _, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations(version, applied_at) VALUES(3, CAST(strftime('%s','now') AS INTEGER)*1000)`); err != nil { return err }
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

func tableExists(db *sql.DB, table string) bool {
	var n int
	return db.QueryRow(`SELECT 1 FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n) == nil
}

func databaseColumns(db *sql.DB, table string) (map[string]bool, error) {
	return queryColumns(db.Query, table)
}

func queryColumns(query func(string, ...any) (*sql.Rows, error), table string) (map[string]bool, error) {
	rows, err := query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		have[name] = true
	}
	return have, rows.Err()
}

// Enqueue returns whether a record was accepted, rejected because the queue
// is full, or rejected because the recorder is closed/failed.
func (r *Recorder) Enqueue(session int64, p device.Event) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		r.RejectedClosed.Add(1)
		r.Dropped.Add(1)
		if r.writeErr != nil { return ErrWriteFailed }
		return ErrClosed
	}
	p = p.Clone()
	select {
	case r.ch <- item{session, p}:
		r.Accepted.Add(1)
		return nil
	default:
		r.RejectedFull.Add(1)
		r.Dropped.Add(1)
		return ErrQueueFull
	}
}

// Record preserves the original non-blocking API. New callers can use Enqueue
// when they need to distinguish accepted, full, and closed outcomes.
func (r *Recorder) Record(session int64, p device.Event) { _ = r.Enqueue(session, p) }

type WriteStats struct {
	Accepted int64
	Committed int64
	RejectedFull int64
	RejectedClosed int64
	Uncommitted int64
	QueueDepth int
	QueueCapacity int
}

func (r *Recorder) WriteStats() WriteStats {
	return WriteStats{
		Accepted: r.Accepted.Load(), Committed: r.Committed.Load(),
		RejectedFull: r.RejectedFull.Load(), RejectedClosed: r.RejectedClosed.Load(),
		Uncommitted: r.Uncommitted.Load(), QueueDepth: len(r.ch), QueueCapacity: cap(r.ch),
	}
}

func (r *Recorder) loop() {
	defer close(r.done)
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	var batch []item
	flush := func() bool {
		if len(batch) == 0 { return true }
		committed, err := r.insert(batch)
		if committed > 0 { r.Committed.Add(int64(committed)) }
		if err != nil {
			failed := append([]item(nil), batch[committed:]...)
			r.mu.Lock()
			if r.writeErr == nil { r.writeErr = fmt.Errorf("报文写入失败：%w", err) }
			r.closed = true // stop producers before draining the accepted queue
			r.failedBatch = append(r.failedBatch, failed...)
			r.Uncommitted.Add(int64(len(failed)))
			r.Dropped.Add(int64(len(failed)))
			r.mu.Unlock()
			clear(batch)
			batch = batch[:0]
			for {
				select {
				case it, ok := <-r.ch:
					if !ok { return false }
					r.mu.Lock()
					r.failedBatch = append(r.failedBatch, it)
					r.mu.Unlock()
					r.Uncommitted.Add(1)
					r.Dropped.Add(1)
				default:
					return false
				}
			}
		}
		clear(batch) // release queued payloads even while the recorder is idle
		batch = batch[:0]
		return true
	}
	for {
		select {
		case it, ok := <-r.ch:
			if !ok { _ = flush(); return }
			if batch = append(batch, it); len(batch) >= 100 {
				if !flush() { return }
			}
		case <-tick.C:
			if !flush() { return }
		}
	}
}

func (r *Recorder) insert(batch []item) (int, error) {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	return r.insertLocked(batch)
}

func (r *Recorder) insertLocked(batch []item) (int, error) {
	err := r.writeLocked(func() error {
		// Rebuild on every retry: rotation requires each session in the new file.
		seen := make(map[int64]struct{})
		for _, it := range batch {
			if _, ok := seen[it.session]; ok { continue }
			if err := r.ensureSessionLocked(it.session); err != nil { return err }
			seen[it.session] = struct{}{}
		}
		return r.insertBatch(batch)
	})
	if err == nil { return len(batch), nil }
	// Split oversized transactions only when SQLite reports the size limit.
	// Return the exact committed prefix so a later failure is never replayed.
	if isFull(err) && len(batch) > 1 {
		middle := len(batch) / 2
		leftCommitted, leftErr := r.insertLocked(batch[:middle])
		if leftErr != nil { return leftCommitted, leftErr }
		rightCommitted, rightErr := r.insertLocked(batch[middle:])
		return leftCommitted + rightCommitted, rightErr
	}
	return 0, err
}

func (r *Recorder) insertBatch(batch []item) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.Prepare(`INSERT INTO packets (session_id, time, request_id, direction, protocol, slave, tx_id, function,
		address, count, raw, status, rtt_us, error, connection_id, raw_codec, operation, metadata) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer st.Close()
	payloadSt, err := tx.Prepare(`INSERT INTO packet_payloads(packet_id, raw_bytes) VALUES (?, ?)`) 
	if err != nil { return err }
	defer payloadSt.Close()
	for _, it := range batch {
		p := it.p
		var rttValue any
		if p.RTTValid || p.RTT > 0 { rttValue = p.RTT.Microseconds() }
		raw, codec, err := encodeData(p.Raw)
		if err != nil {
			return err
		}
		meta, err := storePacketMetadata(p)
		if err != nil {
			return err
		}
		legacy := device.LegacyFields{}
		if p.Legacy != nil {
			legacy = *p.Legacy
		}
		res, err := st.Exec(it.session, p.Time.UnixMicro(), p.RequestID, string(p.Dir), string(p.Protocol), legacy.Slave, legacy.TxID,
			legacy.Function, legacy.Address, legacy.Count, string(p.Status), rttValue, p.Error, p.ConnectionID, codec, p.Operation, meta)
		if err != nil { return err }
		id, err := res.LastInsertId(); if err != nil { return err }
		if p.Raw != nil {
			if _, err := payloadSt.Exec(id, raw); err != nil { return err }
		}
		if isV16Volume(r.path) && p.Protocol == device.ProtocolS7TCP {
			if err := insertS7Details(tx, id, p); err != nil { return err }
		}
	}
	return tx.Commit()
}

// Close 写完缓冲里剩下的记录后关闭数据库。
// Health exposes asynchronous saving failures without blocking communication.
func (r *Recorder) Health() (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Dropped.Load(), errors.Join(r.writeErr, r.maintenanceErr)
}

func (r *Recorder) recordMaintenanceError(err error) {
	if err == nil { return }
	r.mu.Lock()
	r.maintenanceErr = errors.Join(r.maintenanceErr, err)
	r.mu.Unlock()
}

func (r *Recorder) Close() error {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closed = true
		close(r.ch)
		r.mu.Unlock()
		<-r.done
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		r.dbMu.Lock()
		defer r.dbMu.Unlock()
		var closeErrors []error
		if r.readDB != nil { closeErrors = append(closeErrors, r.readDB.Close()); r.readDB = nil }
		if r.db != nil {
			if err := checkpointWAL(r.db); err != nil { closeErrors = append(closeErrors, err) }
			closeErrors = append(closeErrors, r.db.Close()); r.db = nil
		}
		closeErrors = append(closeErrors, r.writeErr)
		r.closeErr = errors.Join(closeErrors...)
		if r.registered {
			last := unregisterRecorder(r.root)
			r.registered = false
			if last && r.closeErr == nil {
				r.archiveInactiveVolumes()
			}
		}
	})
	return r.closeErr
}

// Check synchronous writes after taking dbMu. Queued packets deliberately do
// not use this guard: Close must flush them after marking the recorder closed.
func (r *Recorder) checkOpen() error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return ErrClosed
	}
	return nil
}

// StartSession 在连接建立时调用，返回会话 ID。
func (r *Recorder) StartSession(mode device.Protocol, target string, window int) (int64, error) {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.checkOpen(); err != nil {
		return 0, err
	}
	id, err := nextSessionID()
	if err != nil {
		return 0, err
	}
	uid, err := newSessionUID()
	if err != nil { return 0, err }
	s := sessionRecord{uid: uid, start: time.Now().UnixMilli(), protocol: string(mode), target: target, window: window}
	err = r.writeLocked(func() error { return s.insert(r.db, id) })
	if err != nil {
		return 0, err
	}
	if err == nil {
		r.sessions[id] = s
		r.running.Store(id, true)
	}
	return id, err
}

// EndSession 在断开时调用。
func (r *Recorder) EndSession(id int64) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.checkOpen(); err != nil {
		return err
	}
	r.running.Delete(id)
	end := time.Now().UnixMilli()
	err := r.writeLocked(func() error {
		if err := r.ensureSessionLocked(id); err != nil {
			return err
		}
		_, err := r.db.Exec(`UPDATE sessions SET ended_at = ? WHERE id = ?`, end, id)
		return err
	})
	if err == nil {
		s := r.sessions[id]
		s.end = sql.NullInt64{Int64: end, Valid: true}
		r.sessions[id] = s
	}
	return err
}

// Running 表示会话是本进程里正在进行的连接。没有结束时间、又不在进行中的会话，是程序异常退出留下的。
func (r *Recorder) Running(id int64) bool {
	_, ok := r.running.Load(id)
	return ok
}

// 日志的种类。
const (
	EventConnectFail = "CONNECT_FAIL" // 连接或重连失败
	EventReadFail    = "READ_FAIL"    // 读取窗口开始出错（同一种错误连续出现只记第一次）
	EventReadOK      = "READ_OK"      // 读取窗口恢复正常
	EventDisconnect  = "DISCONNECT"   // 连接中途断开
	EventReconnect   = "RECONNECT"    // 重连成功
	EventConnect     = "CONNECT"      // 连接建立，TCP 记两端地址
)

// Event 是一条日志：连接失败、读取失败与恢复、断开、重连，带原因分析和出错时抓到的原始报文。
type Event struct {
	Time     time.Time
	Kind     string
	Window   int    // 读取窗口编号，与连接有关的为 0
	Detail   string // 一行结论
	Analysis string // 原因分析和原始报文的逐字段解析
	TX, RX   []byte // 出错请求和收到的响应，没有时为空
}

// Log 写一条日志。写得很少（同一种错误连续出现只记一次），直接同步写入。Time 为零值时取当前时间。
func (r *Recorder) Log(session int64, e Event) error {
	stored, err := storeEvent(e)
	if err != nil {
		return err
	}
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if err := r.checkOpen(); err != nil {
		return err
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	return r.writeLocked(func() error {
		if err := r.ensureSessionLocked(session); err != nil { return err }
		tx, err := r.db.Begin()
		if err != nil { return err }
		defer tx.Rollback()
		res, err := tx.Exec(`INSERT INTO events (session_id, time, kind, detail, window, analysis, tx, rx, data_codec) VALUES (?, ?, ?, ?, ?, ?, NULL, NULL, ?)`,
			session, e.Time.UnixMilli(), e.Kind, stored.text(stored.detail, eventDetail), e.Window, stored.text(stored.analysis, eventAnalysis), stored.codec)
		if err != nil { return err }
		id, err := res.LastInsertId(); if err != nil { return err }
		if stored.tx != nil || stored.rx != nil {
			if _, err := tx.Exec(`INSERT INTO event_payloads(event_id, tx_bytes, rx_bytes) VALUES (?, ?, ?)`, id, stored.tx, stored.rx); err != nil { return err }
		}
		return tx.Commit()
	})
}

// Events 按时间正序返回会话的日志。
func (r *Recorder) Events(session int64) ([]Event, error) {
	return r.events(session, -1)
}

func (r *Recorder) events(session int64, limit int) ([]Event, error) {
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	db := r.reader()
	columns, err := databaseColumns(db, "events")
	if err != nil {
		return nil, err
	}
	optional := func(name, fallback string) string {
		if columns[name] { return "e." + name }
		return fallback
	}
	codecColumn := optional("data_codec", "0")
	txExpr, rxExpr := optional("tx", "NULL"), optional("rx", "NULL")
	from := "events e"
	if tableExists(db, "event_payloads") {
		from += " LEFT JOIN event_payloads ep ON ep.event_id=e.id"
		if columns["tx"] { txExpr = "COALESCE(ep.tx_bytes,e.tx)" } else { txExpr = "ep.tx_bytes" }
		if columns["rx"] { rxExpr = "COALESCE(ep.rx_bytes,e.rx)" } else { rxExpr = "ep.rx_bytes" }
	}
	rows, err := db.Query(`SELECT e.time, e.kind, e.detail, `+optional("window", "0")+`, `+optional("analysis", "''")+`, `+txExpr+`, `+rxExpr+`, `+codecColumn+`
		FROM `+from+` WHERE e.session_id = ? ORDER BY e.id DESC LIMIT ?`, session, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var t int64
		var stored storedEvent
		var detail, analysis []byte
		if err := rows.Scan(&t, &e.Kind, &detail, &e.Window, &analysis, &stored.tx, &stored.rx, &stored.codec); err != nil {
			return nil, err
		}
		stored.detail, stored.analysis = detail, analysis
		if err := restoreEvent(&e, stored); err != nil {
			return nil, fmt.Errorf("读取会话 %d 的日志：%w", session, err)
		}
		e.Time = time.UnixMilli(t)
		out = append(out, e)
	}
	slices.Reverse(out)
	return out, rows.Err()
}

// SearchEventsFTS searches the local event-detail index; it never contacts a PLC.
func (r *Recorder) SearchEventsFTS(ctx context.Context, session int64, keyword string, limit int) ([]Event, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" { return nil, errors.New("全文检索关键词不能为空") }
	if len(keyword) > 256 { return nil, errors.New("全文检索关键词不能超过 256 字节") }
	if limit <= 0 { limit = 50 }; if limit > 200 { limit = 200 }
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	db := r.reader()
	columns, err := databaseColumns(db, "events")
	if err != nil { return nil, err }
	optional := func(name, fallback string) string { if columns[name] { return "e."+name }; return fallback }
	txExpr, rxExpr := optional("tx", "NULL"), optional("rx", "NULL")
	from := "events_fts f JOIN events e ON e.id=f.rowid"
	if tableExists(db, "event_payloads") {
		from += " LEFT JOIN event_payloads ep ON ep.event_id=e.id"
		if columns["tx"] { txExpr = "COALESCE(ep.tx_bytes,e.tx)" } else { txExpr = "ep.tx_bytes" }
		if columns["rx"] { rxExpr = "COALESCE(ep.rx_bytes,e.rx)" } else { rxExpr = "ep.rx_bytes" }
	}
	query := `SELECT e.time, e.kind, e.detail, ` + optional("window", "0") + `, ` + optional("analysis", "''") + `, ` + txExpr + `, ` + rxExpr + `, ` + optional("data_codec", "0") + ` FROM ` + from + ` WHERE e.session_id=? AND events_fts MATCH ? ORDER BY e.id DESC LIMIT ?`
	rows, err := db.QueryContext(ctx, query, session, keyword, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event; var stamp int64; var stored storedEvent; var detail, analysis []byte
		if err := rows.Scan(&stamp, &e.Kind, &detail, &e.Window, &analysis, &stored.tx, &stored.rx, &stored.codec); err != nil { return nil, err }
		stored.detail, stored.analysis = detail, analysis
		if err := restoreEvent(&e, stored); err != nil { return nil, err }
		e.Time = time.UnixMilli(stamp); out = append(out, e)
	}
	return out, rows.Err()
}
// Session 是一次连接的概况。
type Session struct {
	ID          int64
	UID         string
	Start, End  time.Time // End 为零值表示进行中或没有正常断开
	Protocol    device.Protocol
	Target      string
	Window      int
	Packets     int
	Errors      int // 状态不是 SENT / SUCCESS 的记录数
	Disconnects int // 连接中途断开的次数
	Faults      int // 连接失败、读取出错的次数（同一种错误连续出现算一次）
}

// Sessions 按时间倒序返回最近的会话。
func (r *Recorder) Sessions(limit int) ([]Session, error) {
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	db := r.reader()
	columns, err := databaseColumns(db, "sessions")
	if err != nil { return nil, err }
	uidColumn := "''"
	if columns["session_uid"] { uidColumn = "session_uid" }
	// LIMIT first keeps summary work proportional to the selected sessions,
	// instead of scanning every archived packet before selecting recent ones.
	rows, err := db.Query(`WITH recent AS (
		SELECT id, `+uidColumn+` AS session_uid, started_at, ended_at, protocol, target, window FROM sessions
		ORDER BY started_at DESC, id DESC LIMIT ?
	)
		SELECT s.id, s.session_uid, s.started_at, s.ended_at, s.protocol, s.target, s.window,
		(SELECT COUNT(*) FROM packets p WHERE p.session_id = s.id),
		(SELECT COUNT(*) FROM packets p WHERE p.session_id = s.id AND p.status NOT IN ('SENT', 'SUCCESS')),
		(SELECT COUNT(*) FROM events e WHERE e.session_id = s.id AND e.kind = 'DISCONNECT'),
		(SELECT COUNT(*) FROM events e WHERE e.session_id = s.id AND e.kind IN ('CONNECT_FAIL', 'READ_FAIL'))
		FROM recent s ORDER BY s.started_at DESC, s.id DESC`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var s Session
		var start int64
		var end sql.NullInt64
		if err := rows.Scan(&s.ID, &s.UID, &start, &end, &s.Protocol, &s.Target, &s.Window, &s.Packets, &s.Errors, &s.Disconnects, &s.Faults); err != nil {
			return nil, err
		}
		s.Start = time.UnixMilli(start)
		if end.Valid {
			s.End = time.UnixMilli(end.Int64)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Packets 返回会话最后 limit 条收发记录，按时间正序。
func (r *Recorder) Packets(session int64, limit int) ([]device.Event, error) {
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	db := r.reader()
	columns, err := databaseColumns(db, "packets")
	if err != nil {
		return nil, err
	}
	connectionColumn := "''"
	if columns["connection_id"] {
		connectionColumn = "connection_id"
	}
	rawExpr := "p.raw"
	from := "packets p"
	if tableExists(db, "packet_payloads") { from += " LEFT JOIN packet_payloads pp ON pp.packet_id=p.id"; rawExpr = "COALESCE(pp.raw_bytes,p.raw)" }
	codecColumn := "0"
	if columns["raw_codec"] {
		codecColumn = "raw_codec"
	}
	operationColumn, metadataColumn := "''", "''"
	if columns["operation"] {
		operationColumn = "operation"
	}
	if columns["metadata"] {
		metadataColumn = "metadata"
	}
	rows, err := db.Query(`SELECT p.time, p.request_id, p.direction, p.protocol, p.slave, p.tx_id, p.function, p.address, p.count, `+rawExpr+`,
		p.status, p.rtt_us, p.error, `+connectionColumn+`, `+codecColumn+`, `+operationColumn+`, `+metadataColumn+` FROM `+from+` WHERE p.session_id = ? ORDER BY p.id DESC LIMIT ?`, session, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []device.Event
	for rows.Next() {
		var p device.Event
		var t int64
		var rtt sql.NullInt64
		var legacy device.LegacyFields
		var codec int
		var metadata string
		var e sql.NullString
		if err := rows.Scan(&t, &p.RequestID, &p.Dir, &p.Protocol, &legacy.Slave, &legacy.TxID, &legacy.Function, &legacy.Address, &legacy.Count, &p.Raw,
			&p.Status, &rtt, &e, &p.ConnectionID, &codec, &p.Operation, &metadata); err != nil {
			return nil, err
		}
		if p.Raw, err = decodeData(p.Raw, codec); err != nil {
			return nil, fmt.Errorf("读取会话 %d 的报文：%w", session, err)
		}
		p.Time = time.UnixMicro(t)
		if rtt.Valid { p.RTT = time.Duration(rtt.Int64)*time.Microsecond; p.RTTValid = true }
		if e.Valid {
			p.Error = e.String
		}
		if err := restorePacketMetadata(&p, metadata, legacy); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// Prune 删除 before 之前的收发记录，以及已经没有记录、也早于 before 的会话。
func (r *Recorder) Prune(before time.Time) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	if archiveInProgress(r.path) {
		if err := r.rotateLocked(); err != nil { return err }
	}
	tx, err := r.db.Begin()
	if err != nil { return err }
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM packets WHERE time < ?`, before.UnixMicro()); err != nil { return err }
	if _, err := tx.Exec(`DELETE FROM events WHERE time < ?`, before.UnixMilli()); err != nil { return err }
	if _, err := tx.Exec(`DELETE FROM sessions WHERE COALESCE(ended_at, started_at) < ?
		AND NOT EXISTS (SELECT 1 FROM packets WHERE session_id = sessions.id)
		AND NOT EXISTS (SELECT 1 FROM events WHERE session_id = sessions.id)`, before.UnixMilli()); err != nil { return err }
	return tx.Commit()
}
