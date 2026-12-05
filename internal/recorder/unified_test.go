package recorder

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"s7-ai-studio/internal/device"
)

func TestUnifiedStorageUsesReadOnlyPoolAndColdPayloadTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "packets.db")
	r, err := Open(path)
	if err != nil { t.Fatal(err) }
	id, err := r.StartSession(device.ProtocolS7TCP, "127.0.0.1:102", 1)
	if err != nil { t.Fatal(err) }
	raw := bytes.Repeat([]byte("S7 packet payload "), 128)
	r.Record(id, device.Event{Time:time.Now(),RequestID:1,Dir:device.DirRX,Protocol:device.ProtocolS7TCP,Status:device.StatusSuccess,Operation:"READ",Raw:raw})
	if err:=r.Log(id,Event{Time:time.Now(),Kind:EventReadFail,Detail:"COTP TSAP 握手失败",Analysis:"Remote TSAP 不匹配",TX:[]byte{3,0,0,7},RX:[]byte{3,0,0,4}});err!=nil{t.Fatal(err)}
	if _,err:=r.readDB.Exec("CREATE TABLE forbidden_write(id INTEGER)");err==nil{t.Fatal("read pool accepted a write")}
	found,err:=r.SearchEventsFTS(context.Background(),id,"TSAP",10)
	if err!=nil||len(found)!=1||found[0].Detail!="COTP TSAP 握手失败"{t.Fatalf("FTS result=%+v err=%v",found,err)}
	sessions,err:=r.Sessions(10)
	if err!=nil||len(sessions)!=1||sessions[0].UID==""{t.Fatalf("session UID missing: %+v err=%v",sessions,err)}
	writeStats,readStats:=r.PoolStats()
	if writeStats.MaxOpenConnections!=1||readStats.MaxOpenConnections>4{t.Fatalf("unexpected pool bounds: writer=%d reader=%d",writeStats.MaxOpenConnections,readStats.MaxOpenConnections)}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	db,err:=readDatabase(path);if err!=nil{t.Fatal(err)};defer db.Close()
	var legacyRaw,storedRaw,legacyTX,storedTX int
	if err:=db.QueryRow("SELECT (SELECT COUNT(*) FROM packets WHERE session_id=? AND raw IS NOT NULL),(SELECT COUNT(*) FROM packet_payloads pp JOIN packets p ON p.id=pp.packet_id WHERE p.session_id=?),(SELECT COUNT(*) FROM events WHERE session_id=? AND tx IS NOT NULL),(SELECT COUNT(*) FROM event_payloads ep JOIN events e ON e.id=ep.event_id WHERE e.session_id=?)",id,id,id,id).Scan(&legacyRaw,&storedRaw,&legacyTX,&storedTX);err!=nil{t.Fatal(err)}
	if legacyRaw!=0||storedRaw!=1||legacyTX!=0||storedTX!=1{t.Fatalf("payloads not separated: packet raw=%d payload=%d event tx=%d payload=%d",legacyRaw,storedRaw,legacyTX,storedTX)}
	packets,err:=(&Recorder{}).PacketsFile(path,id,10)
	if err!=nil||len(packets)!=1||!bytes.Equal(packets[0].Raw,raw){t.Fatalf("packet payload round trip failed: %d %v",len(packets),err)}
	events,err:=(&Recorder{}).EventsFile(path,id)
	if err!=nil||len(events)!=1||!bytes.Equal(events[0].TX,[]byte{3,0,0,7})||!bytes.Equal(events[0].RX,[]byte{3,0,0,4}){t.Fatalf("event payload round trip failed: %+v %v",events,err)}
	for _,view:=range []string{"v_events_readable","v_session_stats","v_recent_errors"}{var n int;if err:=db.QueryRow("SELECT COUNT(*) FROM "+view).Scan(&n);err!=nil{t.Fatalf("view %s unavailable: %v",view,err)}}
}

func TestCompressedArchiveCanBeReadThroughOriginalPath(t *testing.T) {
	dir:=t.TempDir();path:=filepath.Join(dir,"packets.db")
	r,err:=Open(path);if err!=nil{t.Fatal(err)}
	id,err:=r.StartSession(device.ProtocolS7TCP,"plc:102",1);if err!=nil{t.Fatal(err)}
	r.Record(id,device.Event{Time:time.Now(),RequestID:7,Dir:device.DirRX,Protocol:device.ProtocolS7TCP,Status:device.StatusSuccess,Operation:"READ",Raw:[]byte{3,0,0,7}})
	if err:=r.Log(id,Event{Time:time.Now(),Kind:EventReadFail,Detail:"S7 PDU 协商失败",Analysis:"PDU 响应长度不匹配"});err!=nil{t.Fatal(err)}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	if err:=writeAIDiagnostic(path);err!=nil{t.Fatal(err)}
	if err:=gzipDatabase(path,path+".gz");err!=nil{t.Fatal(err)}
	if err:=os.Remove(path);err!=nil{t.Fatal(err)}
	sessions,err:=r.SessionsFile(path,10)
	if err!=nil||len(sessions)!=1||sessions[0].ID!=id{t.Fatalf("compressed session read failed: %+v %v",sessions,err)}
	packets,err:=r.PacketsFile(path,id,10)
	if err!=nil||len(packets)!=1||!bytes.Equal(packets[0].Raw,[]byte{3,0,0,7}){t.Fatalf("compressed packet read failed: %+v %v",packets,err)}
	if _,err:=os.Stat(aiDiagnosticPath(path));err!=nil{t.Fatalf("AI summary not written: %v",err)}
}

func TestAIDiagnosticIsValidAndBounded(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"diagnostic.db")
	r,err:=Open(path);if err!=nil{t.Fatal(err)}
	id,err:=r.StartSession(device.ProtocolS7TCP,"plc:102",1);if err!=nil{t.Fatal(err)}
	r.Record(id,device.Event{Time:time.Now(),RequestID:8,Dir:device.DirRX,Protocol:device.ProtocolS7TCP,Status:device.StatusTimeout,Operation:"READ",Error:"request timeout",Raw:[]byte{3,0,0,7}})
	if err:=r.Log(id,Event{Time:time.Now(),Kind:EventReadFail,Detail:"S7 读取超时",Analysis:"PLC 未返回响应"});err!=nil{t.Fatal(err)}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	data,err:=buildAIDiagnostic(path);if err!=nil{t.Fatal(err)}
	if len(data)>maxAIDiagnosticBytes{t.Fatalf("diagnostic too large: %d",len(data))}
	var payload map[string]any
	if err:=json.Unmarshal(data,&payload);err!=nil{t.Fatal(err)}
	if payload["schema_version"]!=float64(1)||len(payload["sessions"].([]any))!=1||len(payload["fault_windows"].([]any))!=1{t.Fatalf("incomplete diagnostic: %s",data)}
	if strings.Contains(string(data), "plc:102") || strings.Contains(string(data), "payload_hex") {
		t.Fatalf("default AI diagnostic must redact device address and raw payload: %s", data)
	}
	dst:=filepath.Join(t.TempDir(),"export","s7.ai.json")
	if err:=ExportAIDiagnostic(path,dst);err!=nil{t.Fatal(err)}
	if _,err:=os.Stat(dst);err!=nil{t.Fatal(err)}
	private, err := AIDiagnosticJSONWithOptions(path, true, true)
	if err != nil { t.Fatal(err) }
	if !strings.Contains(string(private), "plc:102") || !strings.Contains(string(private), "payload_hex") {
		t.Fatalf("explicit sensitive-data opt-in did not include selected evidence: %s", private)
	}
}
