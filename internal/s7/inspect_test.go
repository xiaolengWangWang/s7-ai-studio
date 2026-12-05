package s7

import (
	"strings"
	"testing"

	"s7-ai-studio/internal/device"
)
func fieldContains(fields []FrameField,name,value string)bool{
	for _,f:=range fields{if strings.Contains(f.Name,name)&&strings.Contains(f.Value,value){return true}}
	return false
}
func TestInspectWriteAddressAndData(t *testing.T){
	a,err:=device.ParseAddress("DB1.R508","REAL",1)
	if err!=nil{t.Fatal(err)}
	p,err:=encodeWrite(3,a,[]byte{0x42,0x48,0,0})
	if err!=nil{t.Fatal(err)}
	raw:=wireBytes(append([]byte{2,0xf0,0x80},p...))
	fields:=InspectFrame(raw)
	if !fieldContains(fields,"DB 编号","1")||!fieldContains(fields,"24 位地址","字节 508")||!fieldContains(fields,"数据字节","42480000")||fieldContains(fields,"解析停止",""){
		t.Fatalf("fields %+v",fields)
	}
	for i:=0;i<len(raw);i++{
		fs:=InspectFrame(raw[:i])
		for _,f:=range fs{if f.Offset<0||f.Length<0||f.Offset+f.Length>i{t.Fatalf("out of range: %+v",f)}}
	}
}
func TestInspectWriteResponseCodes(t *testing.T){
	raw:=[]byte{3,0,0,22,2,0xf0,0x80,0x32,3,0,0,0,1,0,2,0,1,0,0,5,1,0x05}
	f:=InspectFrame(raw)
	if !fieldContains(f,"返回码","0x05"){t.Fatal(f)}
}
func FuzzInspectFrame(f *testing.F){
	f.Add([]byte{3,0,0,7,2,0xf0,0x80})
	f.Fuzz(func(t *testing.T,b []byte){
		for _,field:=range InspectFrame(b){
			if field.Offset<0||field.Length<0||field.Offset+field.Length>len(b){t.Fatalf("out of bounds %+v",field)}
		}
	})
}
