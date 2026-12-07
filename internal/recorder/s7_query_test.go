package recorder

import (
	"context"
	"testing"
	"time"
	"s7-ai-studio/internal/device"
)

func TestS7QueryMatchesOneTargetAndPaginates(t *testing.T){
	r,err:=OpenV16Daily(t.TempDir());if err!=nil{t.Fatal(err)}
	path:=r.Path()
	id,err:=r.StartSession(device.ProtocolS7TCP,"plc:102",1);if err!=nil{t.Fatal(err)}
	for i:=0;i<3;i++{
		err:=r.Enqueue(id,device.Event{Time:time.Now(),RequestID:uint64(i+1),Protocol:device.ProtocolS7TCP,Dir:device.DirRX,Status:device.StatusSuccess,Targets:[]device.Address{{Area:device.AreaDB,DBNumber:1,ByteOffset:520,Type:"LREAL",Count:1},{Area:device.AreaDB,DBNumber:2,ByteOffset:100,Type:"WORD",Count:1}}})
		if err!=nil{t.Fatal(err)}
	}
	if err:=r.Close();err!=nil{t.Fatal(err)}
	ctx:=context.Background();db:=uint16(1);offset:=uint32(520)
	f:=S7PacketFilter{SessionID:id,Area:"DB",DBNumber:&db,ByteOffset:&offset,Limit:2}
	rows,err:=QueryS7PacketsFile(ctx,path,f);if err!=nil||len(rows)!=2{t.Fatalf("page 1 %v %v",rows,err)}
	f.BeforeID=rows[1].PacketID
	rows,err=QueryS7PacketsFile(ctx,path,f);if err!=nil||len(rows)!=1{t.Fatalf("page 2 %v %v",rows,err)}
	f.BeforeID=0;offset=100
	rows,err=QueryS7PacketsFile(ctx,path,f);if err!=nil||len(rows)!=0{t.Fatalf("cross-target false match %v %v",rows,err)}
}
