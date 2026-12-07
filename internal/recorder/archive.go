package recorder

import (
	"compress/gzip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxArchiveCacheEntries = 3
	maxArchiveBytes = 512 << 20
	maxAIDiagnosticBytes = 100 << 10
)

var archiveCacheMu sync.Mutex

// OpenArchiveReadOnly opens a plain SQLite database or a compressed .db.gz archive.
func OpenArchiveReadOnly(archivePath, cacheDir string) (*sql.DB, error) {
	path, err := archivePathForRead(archivePath, cacheDir)
	if err != nil { return nil, err }
	return openReadPool(path)
}

func archivePathForRead(path, cacheDir string) (string, error) {
	if !strings.HasSuffix(path, ".gz") {
		if _, err := os.Stat(path); err == nil { return path, nil } else if !errors.Is(err, os.ErrNotExist) { return "", err }
		if _, err := os.Stat(path + ".gz"); err != nil { return "", err }
		path += ".gz"
	}
	if cacheDir == "" {
		cacheDir, _ = os.UserCacheDir()
		if cacheDir == "" { cacheDir = os.TempDir() }
		cacheDir = filepath.Join(cacheDir, "S7AIStudio", "archive-cache")
	}
	return materializeArchive(path, cacheDir)
}

func materializeArchive(archivePath, cacheDir string) (string, error) {
	archiveCacheMu.Lock()
	defer archiveCacheMu.Unlock()
	info, err := os.Stat(archivePath)
	if err != nil { return "", err }
	if err := os.MkdirAll(cacheDir, 0o700); err != nil { return "", err }
	absolute, err := filepath.Abs(archivePath)
	if err != nil { return "", err }
	key := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", absolute, info.Size(), info.ModTime().UnixNano())))
	base := strings.TrimSuffix(filepath.Base(archivePath), ".gz")
	cachePath := filepath.Join(cacheDir, base+"-"+hex.EncodeToString(key[:8])+".db")
	if validSQLiteFile(cachePath) {
		now := time.Now(); _ = os.Chtimes(cachePath, now, now); pruneArchiveCache(cacheDir, cachePath); return cachePath, nil
	}
	src, err := os.Open(archivePath)
	if err != nil { return "", err }
	defer src.Close()
	zr, err := gzip.NewReader(src)
	if err != nil { return "", fmt.Errorf("打开 SQLite 压缩归档失败：%w", err) }
	defer zr.Close()
	tmp, err := os.CreateTemp(cacheDir, ".archive-*.tmp")
	if err != nil { return "", err }
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	n, err := io.Copy(tmp, io.LimitReader(zr, maxArchiveBytes+1))
	if err == nil && n > maxArchiveBytes { err = fmt.Errorf("归档解压后超过 %d 字节上限", maxArchiveBytes) }
	if err == nil { err = tmp.Sync() }
	closeErr := tmp.Close()
	if err == nil { err = closeErr }
	if err != nil { return "", err }
	if !validSQLiteFile(tmpPath) { return "", errors.New("压缩归档解压后不是有效的 SQLite 数据库") }
	if err := os.Rename(tmpPath, cachePath); err != nil { return "", err }
	now := time.Now(); _ = os.Chtimes(cachePath, now, now)
	pruneArchiveCache(cacheDir, cachePath)
	return cachePath, nil
}

func validSQLiteFile(path string) bool {
	f, err := os.Open(path); if err != nil { return false }; defer f.Close()
	var header [16]byte
	if _, err := io.ReadFull(f, header[:]); err != nil { return false }
	return string(header[:]) == "SQLite format 3\x00"
}

func pruneArchiveCache(dir, keep string) {
	entries, err := os.ReadDir(dir); if err != nil { return }
	type cached struct { path string; modified time.Time }
	var files []cached
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") { continue }
		info, err := entry.Info(); if err == nil { files = append(files, cached{filepath.Join(dir,entry.Name()),info.ModTime()}) }
	}
	slices.SortFunc(files, func(a,b cached) int { return a.modified.Compare(b.modified) })
	extra := len(files)-maxArchiveCacheEntries
	for _, file := range files { if extra<=0 { break }; if file.path==keep { continue }; if os.Remove(file.path)==nil { extra-- } }
}

func fileSHA256(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil { return sum, err }
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil { return sum, err }
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func gzipDatabase(path, destination string) error {
	sourceHash, err := fileSHA256(path)
	if err != nil { return err }
	if _, err := os.Stat(destination); err == nil {
		archivedHash, validateErr := validateGzipDatabase(destination)
		if validateErr == nil && archivedHash == sourceHash { return nil }
		if err := os.Remove(destination); err != nil { return err }
	} else if !errors.Is(err, os.ErrNotExist) { return err }
	src,err:=os.Open(path);if err!=nil{return err};defer src.Close()
	tmp,err:=os.CreateTemp(filepath.Dir(destination),".sqlite-archive-*.tmp");if err!=nil{return err}
	tmpPath:=tmp.Name();defer os.Remove(tmpPath)
	zw,err:=gzip.NewWriterLevel(tmp,gzip.BestSpeed);if err!=nil{tmp.Close();return err}
	zw.Header.ModTime=time.Time{};zw.Header.OS=255
	_,err=io.Copy(zw,src);closeGzip:=zw.Close();if err==nil{err=closeGzip};if err==nil{err=tmp.Sync()}
	closeFile:=tmp.Close();if err==nil{err=closeFile};if err!=nil{return err}
	archivedHash, err := validateGzipDatabase(tmpPath)
	if err != nil { return err }
	if archivedHash != sourceHash { return errors.New("SQLite 源库与 GZIP 归档 SHA-256 不一致") }
	return os.Rename(tmpPath,destination)
}

func validateGzipDatabase(path string) ([32]byte, error) {
	var sum [32]byte
	f,err:=os.Open(path);if err!=nil{return sum,err};defer f.Close()
	zr,err:=gzip.NewReader(f);if err!=nil{return sum,err};defer zr.Close()
	var header [16]byte
	if _,err:=io.ReadFull(zr,header[:]);err!=nil{return sum,err}
	if string(header[:])!="SQLite format 3\x00"{return sum,errors.New("压缩文件不是 SQLite 数据库")}
	h := sha256.New()
	_, _ = h.Write(header[:])
	if _,err:=io.Copy(h,zr);err!=nil{return sum,err}
	copy(sum[:],h.Sum(nil))
	return sum,nil
}

func aiDiagnosticPath(path string) string {
	if strings.HasSuffix(path,".gz"){path=strings.TrimSuffix(path,".gz")}
	return strings.TrimSuffix(path,filepath.Ext(path))+".ai.json"
}

// An unsupported or partially initialized S7 volume remains on disk. Check
// before creating an archive marker, and before any maintenance opens a writer.
func (r *Recorder) scheduleArchive(path string) {
	if isV16Volume(path) {
		if err := preflightS7Volume(path, false); err != nil {
			if !errors.Is(err, ErrS7VolumeFormat) {
				r.recordMaintenanceError(fmt.Errorf("检查待归档分卷 %s 失败：%w", path, err))
			}
			return
		}
	}
	if err := markArchiveInProgress(path); err == nil {
		go r.archiveAndPruneAsync(path)
	}
}

func (r *Recorder) archiveAndPruneAsync(path string) {
	if path==""{return}
	defer os.Remove(archiveMarkerPath(path))
	if _, err := os.Stat(path); err != nil {
		r.recordMaintenanceError(fmt.Errorf("归档源文件不可用 %s：%w", path, err))
		return
	}
	db, err := sql.Open(driverName, writeDSN(path))
	if err != nil { r.recordMaintenanceError(err); return }
	db.SetMaxOpenConns(1)
	checkpointErr := checkpointWAL(db)
	closeErr := db.Close()
	if checkpointErr == nil { checkpointErr = closeErr }
	if checkpointErr != nil {
		r.recordMaintenanceError(fmt.Errorf("分卷 %s WAL 检查点受阻，保留原库及 WAL：%w", path, checkpointErr))
		return
	}
	aiErr:=writeAIDiagnostic(path)
	gzipPath:=path+".gz"
	if err:=gzipDatabase(path,gzipPath);err!=nil{
		r.recordMaintenanceError(fmt.Errorf("压缩分卷 %s 失败：%w", path, err))
		return
	}
	if aiErr==nil {
		if err:=os.Remove(path);err!=nil{
			r.recordMaintenanceError(fmt.Errorf("归档已生成但原库未删除 %s：%w", path, err))
			return
		}
	} else {
		r.recordMaintenanceError(fmt.Errorf("分卷 %s AI 诊断包生成失败，保留原库：%w", path, aiErr))
	}
	if err:=r.pruneArchives();err!=nil{r.recordMaintenanceError(err)}
}

func (r *Recorder) pruneArchives() error {
	entries,err:=os.ReadDir(filepath.Dir(r.root));if err!=nil{return err}
	type archive struct{path string;index int64}
	var files []archive
	for _,entry:=range entries{
		if entry.IsDir()||!strings.HasSuffix(entry.Name(),".gz"){continue}
		path:=filepath.Join(filepath.Dir(r.root),entry.Name())
		index,ok:=r.fileIndex(path);if !ok{continue}
		if isV16Volume(path) {
			plain := strings.TrimSuffix(path, ".gz")
			// A rejected source may already have a companion archive. Keep
			// both files out of retention until the source can be validated.
			if err := preflightS7Volume(plain, false); err != nil && !errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		files=append(files,archive{path,index})
	}
	slices.SortFunc(files,func(a,b archive)int{if a.index<b.index{return -1};if a.index>b.index{return 1};return 0})
	for len(files)>10{
		old:=files[0];files=files[1:]
		if err:=os.Remove(old.path);err!=nil&&!errors.Is(err,os.ErrNotExist){continue}
		_ = os.Remove(aiDiagnosticPath(old.path))
	}
	return nil
}

type aiDiagnostic struct {
	SchemaVersion int `json:"schema_version"`
	GeneratedAt time.Time `json:"generated_at"`
	Database string `json:"database"`
	Sessions []aiSession `json:"sessions"`
	ErrorGroups []aiErrorGroup `json:"error_groups"`
	FaultWindows []aiFaultWindow `json:"fault_windows"`
}
type aiSession struct {
	ID int64 `json:"id"`
	UID string `json:"session_uid,omitempty"`
	Protocol string `json:"protocol"`
	Target string `json:"target,omitempty"`
	StartedAt time.Time `json:"started_at"`
	EndedAt time.Time `json:"ended_at,omitempty"`
	Packets int `json:"packets"`
	Errors int `json:"errors"`
	Faults int `json:"faults"`
}
type aiErrorGroup struct {
	Status string `json:"status"`
	Error string `json:"error,omitempty"`
	Count int64 `json:"count"`
	First time.Time `json:"first_at"`
	Last time.Time `json:"last_at"`
}
type aiFaultWindow struct {
	SessionID int64 `json:"session_id"`
	Time time.Time `json:"time"`
	Kind string `json:"kind"`
	Detail string `json:"detail"`
	Analysis string `json:"analysis,omitempty"`
	NearbyPackets []aiPacket `json:"nearby_packets,omitempty"`
}
type aiPacket struct {
	Time time.Time `json:"time"`
	Direction string `json:"direction"`
	Status string `json:"status"`
	Operation string `json:"operation,omitempty"`
	PayloadHex string `json:"payload_hex,omitempty"`
	Truncated bool `json:"payload_truncated,omitempty"`
}

type aiDiagnosticOptions struct {
	includeDeviceAddress bool
	includeRawPayload bool
}

func buildAIDiagnostic(path string) ([]byte,error) {
	return buildAIDiagnosticWithOptions(path, aiDiagnosticOptions{})
}

func buildAIDiagnosticWithOptions(path string, options aiDiagnosticOptions) ([]byte,error) {
	db,err:=readDatabase(path);if err!=nil{return nil,err};defer db.Close()
	out:=aiDiagnostic{SchemaVersion:1,GeneratedAt:time.Now().UTC(),Database:filepath.Base(path)}
	sessions,err:=(&Recorder{db:db}).Sessions(20);if err!=nil{return nil,err}
	for _,s:=range sessions{
		x:=aiSession{ID:s.ID,UID:s.UID,Protocol:string(s.Protocol),StartedAt:s.Start.UTC(),Packets:s.Packets,Errors:s.Errors,Faults:s.Faults}
		if options.includeDeviceAddress { x.Target = s.Target }
		if !s.End.IsZero(){x.EndedAt=s.End.UTC()};out.Sessions=append(out.Sessions,x)
	}
	groups,err:=db.Query(`SELECT status,COALESCE(error,''),COUNT(*),MIN(time),MAX(time)
		FROM packets WHERE status NOT IN ('SENT','SUCCESS')
		GROUP BY status,error ORDER BY COUNT(*) DESC LIMIT 20`)
	if err!=nil{return nil,err}
	for groups.Next(){
		var g aiErrorGroup;var first,last int64
		if err:=groups.Scan(&g.Status,&g.Error,&g.Count,&first,&last);err!=nil{groups.Close();return nil,err}
		g.Error=truncateText(g.Error,512);g.First=time.UnixMicro(first).UTC();g.Last=time.UnixMicro(last).UTC();out.ErrorGroups=append(out.ErrorGroups,g)
	}
	if err:=groups.Err();err!=nil{groups.Close();return nil,err};groups.Close()
	events,err:=db.Query(`SELECT session_id,time,kind,detail,analysis FROM events
		WHERE kind IN ('CONNECT_FAIL','READ_FAIL','DISCONNECT') ORDER BY id DESC LIMIT 10`)
	if err!=nil{return nil,err}
	type fault struct{session,stamp int64;kind,detail,analysis string}
	var faults []fault
	for events.Next(){var x fault;if err:=events.Scan(&x.session,&x.stamp,&x.kind,&x.detail,&x.analysis);err!=nil{events.Close();return nil,err};faults=append(faults,x)}
	if err:=events.Err();err!=nil{events.Close();return nil,err};events.Close()
	for _,f:=range faults{
		w:=aiFaultWindow{SessionID:f.session,Time:time.UnixMilli(f.stamp).UTC(),Kind:f.kind,Detail:truncateText(f.detail,1024),Analysis:truncateText(f.analysis,2048)}
		rawExpr:="p.raw";from:="packets p"
		if tableExists(db,"packet_payloads"){from+=" LEFT JOIN packet_payloads pp ON pp.packet_id=p.id";rawExpr="COALESCE(pp.raw_bytes,p.raw)"}
		rows,err:=db.Query(`SELECT p.time,p.direction,p.status,p.operation,`+rawExpr+`,p.raw_codec FROM `+from+`
			WHERE p.session_id=? ORDER BY ABS(p.time-?),p.id LIMIT 10`,f.session,f.stamp*1000)
		if err!=nil{return nil,err}
		for rows.Next(){
			var p aiPacket;var stamp int64;var raw []byte;var codec int
			if err:=rows.Scan(&stamp,&p.Direction,&p.Status,&p.Operation,&raw,&codec);err!=nil{rows.Close();return nil,err}
			p.Time=time.UnixMicro(stamp).UTC()
			if options.includeRawPayload && len(raw)>0 {
				decoded,err:=decodeDataLimit(raw,codec,1<<20)
				if err==nil { p.Truncated=len(decoded)>128; decoded=decoded[:min(len(decoded),128)]; p.PayloadHex=hex.EncodeToString(decoded) } else { p.Truncated=true }
			}
			w.NearbyPackets=append(w.NearbyPackets,p)
		}
		if err:=rows.Err();err!=nil{rows.Close();return nil,err};rows.Close()
		out.FaultWindows=append(out.FaultWindows,w)
	}
	data,err:=json.MarshalIndent(out,"","  ");if err!=nil{return nil,err}
	if len(data)>maxAIDiagnosticBytes{
		for i:=range out.FaultWindows{if len(out.FaultWindows[i].NearbyPackets)>5{out.FaultWindows[i].NearbyPackets=out.FaultWindows[i].NearbyPackets[:5]}}
		data,err=json.MarshalIndent(out,"","  ");if err!=nil{return nil,err}
	}
	if len(data)>maxAIDiagnosticBytes{return nil,fmt.Errorf("AI 诊断包超过 %d 字节上限",maxAIDiagnosticBytes)}
	return data,nil
}

func truncateText(s string,n int)string{if len(s)<=n{return s};return s[:n]+"…"}

func writeAIDiagnostic(path string) error {
	data,err:=buildAIDiagnostic(path);if err!=nil{return err}
	destination:=aiDiagnosticPath(path)
	tmp,err:=os.CreateTemp(filepath.Dir(destination),".ai-diagnostic-*.tmp");if err!=nil{return err}
	tmpPath:=tmp.Name();defer os.Remove(tmpPath)
	if _,err=tmp.Write(data);err==nil{err=tmp.Sync()}
	closeErr:=tmp.Close();if err==nil{err=closeErr};if err!=nil{return err}
	return os.Rename(tmpPath,destination)
}

// AIDiagnosticJSON returns the bounded local evidence package for preview or manual export.
func AIDiagnosticJSON(databasePath string) ([]byte, error) { return buildAIDiagnostic(databasePath) }

// AIDiagnosticJSONWithOptions includes sensitive device addresses and/or raw
// payload bytes only when the caller explicitly opts in.
func AIDiagnosticJSONWithOptions(databasePath string, includeDeviceAddress, includeRawPayload bool) ([]byte, error) {
	return buildAIDiagnosticWithOptions(databasePath, aiDiagnosticOptions{
		includeDeviceAddress: includeDeviceAddress,
		includeRawPayload: includeRawPayload,
	})
}

// ExportAIDiagnostic creates a local JSON evidence package; it never uploads data.
func ExportAIDiagnostic(databasePath,destination string) error {
	data,err:=buildAIDiagnostic(databasePath);if err!=nil{return err}
	if err:=os.MkdirAll(filepath.Dir(destination),0o755);err!=nil{return err}
	return os.WriteFile(destination,data,0o600)
}
