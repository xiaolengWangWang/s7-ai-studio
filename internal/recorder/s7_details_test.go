package recorder

import (
	"testing"
	"time"

	"s7-ai-studio/internal/device"
)

func TestS7DedicatedDetailsAndTargets(t *testing.T) {
	r,err:=OpenV16Daily(t.TempDir());if err!=nil{t.Fatal(err)}
	path:=r.Path()
	id,err:=r.StartSession(device.ProtocolS7TCP,"plc:102",1);if err!=nil{t.Fatal(err)}
	raw:=[]byte{3,0,0,19,2,0xf0,0x80,0x32,3,0,0,0x12,0x34,0,0,0,0,0x81,4}
	a:=device.Address{Area:device.AreaDB,DBNumber:1,ByteOffset:520,Type:"LREAL",Count:1}
	if err:=r.Enqueue(id,device.Event{Time:time.Now(),Protocol:device.ProtocolS7TCP,Dir:device.DirRX,Status:device.StatusException,Raw:raw,Targets:[]device.Address{a},Operation:"READ"});err!=nil{t.Fatal(err)}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	db,err:=readDatabase(path);if err!=nil{t.Fatal(err)};defer db.Close()
	var ref,kind,ec,code int
	if err:=db.QueryRow("SELECT pdu_reference,rosctr,error_class,error_code FROM s7_packet_details").Scan(&ref,&kind,&ec,&code);err!=nil{t.Fatal(err)}
	if ref!=0x1234||kind!=3||ec!=0x81||code!=4{t.Fatalf("incorrect header %d %d %d %d",ref,kind,ec,code)}
	var area,typ string;var dbno,offset int
	if err:=db.QueryRow("SELECT area,db_number,byte_offset,data_type FROM s7_packet_targets").Scan(&area,&dbno,&offset,&typ);err!=nil{t.Fatal(err)}
	if area!="DB"||dbno!=1||offset!=520||typ!="LREAL"{t.Fatalf("incorrect target %s %d %d %s",area,dbno,offset,typ)}
	if ref,_,_,_:=s7Header(raw[:12]);ref!=nil{t.Fatal("truncated frame decoded")}
}
