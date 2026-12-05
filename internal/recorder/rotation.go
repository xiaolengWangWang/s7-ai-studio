package recorder

import (
	"cmp"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"s7-ai-studio/internal/device"
)

// checkpointWAL requires every WAL frame to be copied into the main database
// before the source file can be compressed or removed.
func checkpointWAL(db *sql.DB) error {
	var busy, logFrames, checkpointed int64
	if err := db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointed); err != nil { return err }
	if busy != 0 || (logFrames >= 0 && checkpointed < logFrames) {
		return fmt.Errorf("WAL 检查点未完成：busy=%d log=%d checkpointed=%d", busy, logFrames, checkpointed)
	}
	return nil
}


// MaxFileBytes limits each SQLite database to 50 MB (decimal bytes).
// SQLite's temporary WAL/SHM files are separate from the database file.
const MaxFileBytes int64 = 50_000_000

type sessionRecord struct {
	uid              string
	start            int64
	end              sql.NullInt64
	protocol, target string
	window           int
}

func (s sessionRecord) insert(db *sql.DB, id int64) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO sessions (id, session_uid, started_at, ended_at, protocol, target, window) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, s.uid, s.start, s.end, s.protocol, s.target, s.window)
	return err
}

// Random process prefix plus increasing IDs avoids reusing IDs after rotation,
// while preserving creation order for sessions started in the same millisecond.
var sessionIDs struct {
	sync.Mutex
	next int64
}

func newSessionUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil { return "", err }
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func nextSessionID() (int64, error) {
	sessionIDs.Lock()
	defer sessionIDs.Unlock()
	if sessionIDs.next == 0 {
		n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
		if err != nil {
			return 0, err
		}
		sessionIDs.next = n.Int64() + 1
	}
	id := sessionIDs.next
	sessionIDs.next++
	return id, nil
}

var recorderRegistry = struct {
	sync.Mutex
	active map[string]int
}{active: make(map[string]int)}

func recorderRootKey(root string) string {
	absolute, err := filepath.Abs(root)
	if err == nil { root = absolute }
	return filepath.Clean(root)
}

func registerRecorder(root string) {
	key := recorderRootKey(root)
	recorderRegistry.Lock()
	recorderRegistry.active[key]++
	recorderRegistry.Unlock()
}

func unregisterRecorder(root string) bool {
	key := recorderRootKey(root)
	recorderRegistry.Lock()
	defer recorderRegistry.Unlock()
	if recorderRegistry.active[key] > 1 {
		recorderRegistry.active[key]--
		return false
	}
	delete(recorderRegistry.active, key)
	return true
}

func activeRecorderCount(root string) int {
	key := recorderRootKey(root)
	recorderRegistry.Lock()
	defer recorderRegistry.Unlock()
	return recorderRegistry.active[key]
}

// archiveInactiveVolumes compresses older, fully closed volumes after the last
// writer closes. The newest volume remains the append target on the next open.
func (r *Recorder) archiveInactiveVolumes() {
	files, err := r.Files()
	if err != nil || len(files) < 2 { return }
	for _, path := range files[:len(files)-1] {
		if strings.HasSuffix(path, ".gz") { continue }
		if err := markArchiveInProgress(path); err == nil {
			go r.archiveAndPruneAsync(path)
		}
	}
}

// Path is the file currently receiving records, which changes at rotation.
func (r *Recorder) Path() string {
	r.dbMu.RLock()
	defer r.dbMu.RUnlock()
	return r.path
}

// now is the clock for daily file names; tests replace it.
var now = time.Now

func today() string { return now().Format("20060102") }

// dayKey separates the date from the per-day number in daily file indexes.
const dayKey = 1_000_000

// fileIndex orders database files. Numbered files (packets-000001.db) use their
// number; daily files (packets-20261010-001.sqlite3) use date*dayKey + number.
// int64 keeps the date key intact on 32-bit ARM.
func (r *Recorder) fileIndex(path string) (int64, bool) {
	if strings.HasSuffix(path, ".gz") { path = strings.TrimSuffix(path, ".gz") }
	if !r.daily && path == r.root { return 0, true }
	ext := filepath.Ext(r.root)
	prefix := strings.TrimSuffix(filepath.Base(r.root), ext) + "-"
	name := filepath.Base(path)
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ext) { return 0, false }
	middle := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ext)
	if !r.daily {
		n, err := strconv.ParseInt(middle, 10, 64)
		return n, err == nil && n > 0
	}
	day, num, ok := strings.Cut(middle, "-")
	d, err := strconv.ParseInt(day, 10, 64)
	n, err2 := strconv.ParseInt(num, 10, 64)
	if !ok || len(day) != 8 || err != nil || err2 != nil || n <= 0 || n >= dayKey {
		return 0, false
	}
	return d*dayKey + n, true
}

// fileDay is the YYYYMMDD date of a daily file, or "" for other files.
func (r *Recorder) fileDay(path string) string {
	if k, ok := r.fileIndex(path); ok && r.daily {
		return strconv.FormatInt(k/dayKey, 10)
	}
	return ""
}

const (
	archiveMarkerSuffix = ".archiving"
	archiveMarkerStaleAfter = 15 * time.Minute
)

func archiveMarkerPath(path string) string { return path + archiveMarkerSuffix }

// archiveInProgress hides a source database while a background archive is being
// published. A stale marker is recovered after a crashed archiver.
func archiveInProgress(path string) bool {
	marker := archiveMarkerPath(path)
	info, err := os.Stat(marker)
	if errors.Is(err, os.ErrNotExist) { return false }
	if err != nil { return true }
	if time.Since(info.ModTime()) > archiveMarkerStaleAfter {
		if os.Remove(marker) == nil { return false }
	}
	return true
}

func markArchiveInProgress(path string) error {
	f, err := os.OpenFile(archiveMarkerPath(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil { return err }
	return f.Close()
}

// Files lists the original database and its numbered successors, oldest first.
// In daily mode it lists the daily files, oldest day first.
func (r *Recorder) Files() ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(r.root))
	if err != nil {
		return nil, err
	}
	byIndex := make(map[int64]string)
	for _, entry := range entries {
		if entry.IsDir() { continue }
		path := filepath.Join(filepath.Dir(r.root), entry.Name())
		compressed := strings.HasSuffix(path, ".gz")
		index, ok := r.fileIndex(path)
		if !ok { continue }
		old := byIndex[index]
		// Prefer a completed archive, but keep the source visible while another
		// Recorder may still need to copy its session metadata.
		if old == "" || (compressed && !strings.HasSuffix(old, ".gz")) { byIndex[index] = path }
	}
	files := make([]string, 0, len(byIndex))
	for _, path := range byIndex { files = append(files, path) }
	slices.SortFunc(files, func(a, b string) int { x, _ := r.fileIndex(a); y, _ := r.fileIndex(b); return cmp.Compare(x, y) })
	return files, nil
}

// reserveFile creates the next empty database file and returns its path:
// packets-000002.db after packets-000001.db, or in daily mode the next number
// for today, packets-20261010-002.sqlite3.
func (r *Recorder) reserveFile() (string, error) {
	files, err := r.Files()
	if err != nil {
		return "", err
	}
	day := today()
	var n int64
	for _, f := range files {
		k, _ := r.fileIndex(f)
		switch {
		case !r.daily:
			n = max(n, k)
		case r.fileDay(f) == day:
			n = max(n, k%dayKey)
		}
	}
	ext := filepath.Ext(r.root)
	base := strings.TrimSuffix(r.root, ext)
	for {
		n++
		path := fmt.Sprintf("%s-%06d%s", base, n, ext)
		if r.daily {
			path = fmt.Sprintf("%s-%s-%03d%s", base, day, n, ext)
		}
		// An archive marker or compressed archive still owns this sequence number.
		if archiveInProgress(path) { continue }
		if _, err := os.Stat(path + ".gz"); err == nil { continue } else if !errors.Is(err, os.ErrNotExist) { return "", err }
		// Reserve a unique filename even when several application processes rotate.
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := file.Close(); err != nil {
			return "", err
		}
		return path, nil
	}
}

func (r *Recorder) rotateLocked() error {
	r.dbMu.Lock()
	defer r.dbMu.Unlock()
	path, err := r.reserveFile()
	if err != nil {
		return err
	}
	next, nextRead, err := openDatabasePools(path)
	if err != nil { return err }
	oldPath, old, oldRead := r.path, r.db, r.readDB
	r.db, r.readDB, r.path = next, nextRead, path
	// dbMu excludes in-flight readers. Close the read pool before checkpointing
	// and closing the old writer so its WAL can become a self-contained file.
	var closeErr error
	if oldRead != nil { closeErr = errors.Join(closeErr, oldRead.Close()) }
	checkpointOK := true
	if old != nil {
		if err := checkpointWAL(old); err != nil {
			checkpointOK = false
			r.recordMaintenanceError(fmt.Errorf("分卷 %s 暂不归档：%w", oldPath, err))
		}
		closeErr = errors.Join(closeErr, old.Close())
	}
	if closeErr == nil && checkpointOK && activeRecorderCount(r.root) == 1 {
		// Do not compress a volume while another Recorder can still be writing it.
		if err := markArchiveInProgress(oldPath); err == nil {
			go r.archiveAndPruneAsync(oldPath)
		}
	}
	return closeErr
}

func retryBusy(write func() error) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		err = write()
		if !isBusy(err) { return err }
		time.Sleep(time.Duration(25<<attempt) * time.Millisecond)
	}
	return err
}

func (r *Recorder) writeLocked(write func() error) error {
	if archiveInProgress(r.path) {
		if err := r.rotateLocked(); err != nil { return err }
	}
	if r.daily && r.fileDay(r.path) != today() {
		// Past midnight: continue in a file for the new day. Sessions that
		// span midnight are copied into it by ensureSessionLocked.
		if err := r.rotateLocked(); err != nil {
			return err
		}
	}
	err := retryBusy(write)
	if !isFull(err) {
		return err
	}
	if err := r.rotateLocked(); err != nil {
		return err
	}
	// One retry only: a single row larger than an empty file cannot be stored.
	return retryBusy(write)
}

func (r *Recorder) ensureSessionLocked(id int64) error {
	var exists int
	err := r.db.QueryRow("SELECT 1 FROM sessions WHERE id = ?", id).Scan(&exists)
	if err == nil {
		if _, ok := r.sessions[id]; !ok {
			var s sessionRecord
			if err := r.db.QueryRow("SELECT started_at, session_uid, ended_at, protocol, target, window FROM sessions WHERE id = ?", id).Scan(&s.start, &s.uid, &s.end, &s.protocol, &s.target, &s.window); err != nil {
				return err
			}
			r.sessions[id] = s
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if s, ok := r.sessions[id]; ok {
		return s.insert(r.db, id)
	}
	files, err := r.Files()
	if err != nil {
		return err
	}
	for i := len(files) - 1; i >= 0; i-- {
		if files[i] == r.path {
			continue
		}
		db, err := readDatabase(files[i])
		if err != nil {
			return err
		}
		var s sessionRecord
		err = db.QueryRow("SELECT started_at, ended_at, protocol, target, window FROM sessions WHERE id = ?", id).Scan(&s.start, &s.end, &s.protocol, &s.target, &s.window)
		db.Close()
		if err == nil {
			r.sessions[id] = s
			return s.insert(r.db, id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return fmt.Errorf("找不到报文会话 %d", id)
}

func readDatabase(path string) (*sql.DB, error) {
	return OpenArchiveReadOnly(path, "")
}

// Snapshot copies the database at path, including rows still in its WAL, into a
// new self-contained file dst (which must not exist). It is safe while writing.
func Snapshot(path, dst string) error {
	var err error
	path, err = archivePathForRead(path, "")
	if err != nil { return err }
	if _, err := os.Stat(dst); err == nil { return fmt.Errorf("快照目标已存在：%s", dst) } else if !errors.Is(err, os.ErrNotExist) { return err }
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".sqlite-snapshot-*.tmp")
	if err != nil { return err }
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil { _ = os.Remove(tmpPath); return err }
	if err := os.Remove(tmpPath); err != nil { return err }
	defer os.Remove(tmpPath)
	db, err := sql.Open(driverName, snapshotDSN(path))
	if err != nil { return err }
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`VACUUM INTO ?`, tmpPath)
	closeErr := db.Close()
	if err == nil { err = closeErr }
	if err != nil { return err }
	if !validSQLiteFile(tmpPath) { return errors.New("VACUUM INTO 生成的快照不是有效 SQLite 数据库") }
	check, err := sql.Open(driverName, readDSN(tmpPath))
	if err != nil { return err }
	var integrity string
	err = check.QueryRow("PRAGMA integrity_check").Scan(&integrity)
	closeErr = check.Close()
	if err == nil { err = closeErr }
	if err != nil { return err }
	if integrity != "ok" { return fmt.Errorf("快照完整性检查失败：%s", integrity) }
	return os.Rename(tmpPath, dst)
}

// File queries use independent read-only connections, including for the active
// file, so a UI refresh can safely overlap writes and a file rotation.
func (r *Recorder) SessionsFile(path string, limit int) ([]Session, error) {
	db, err := readDatabase(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return (&Recorder{db: db}).Sessions(limit)
}

func (r *Recorder) PacketsFile(path string, session int64, limit int) ([]device.Event, error) {
	db, err := readDatabase(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return (&Recorder{db: db}).Packets(session, limit)
}

func (r *Recorder) EventsFile(path string, session int64) ([]Event, error) {
	return r.RecentEventsFile(path, session, -1)
}

func (r *Recorder) RecentEventsFile(path string, session int64, limit int) ([]Event, error) {
	db, err := readDatabase(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return (&Recorder{db: db}).events(session, limit)
}
