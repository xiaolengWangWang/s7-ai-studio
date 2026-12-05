package ui

import (
	"strings"
	"testing"
	"time"

	"s7-ai-studio/internal/service"
)
func validSavedProfile(name,target string)savedConnection{
	cfg:=service.DefaultConfig();cfg.Target=target
	return savedConnection{Name:name,Config:cfg}
}
func TestProfileExportRoundTrip(t *testing.T){
	in:=[]savedConnection{validSavedProfile("站点 A","127.0.0.1:102")}
	data,err:=encodeProfileExport(in);if err!=nil{t.Fatal(err)}
	out,err:=decodeProfileExport(data);if err!=nil{t.Fatal(err)}
	if len(out)!=1||out[0].Name!=in[0].Name||out[0].Config.Target!=in[0].Config.Target||out[0].Config.Timeout!=2*time.Second{t.Fatalf("%+v",out)}
}
func TestProfileImportAtomicAndStrict(t *testing.T){
	data,err:=encodeProfileExport([]savedConnection{validSavedProfile("A","127.0.0.1:102")});if err!=nil{t.Fatal(err)}
	in,err:=decodeProfileExport(data);if err!=nil{t.Fatal(err)}
	if _,err=mergeImportedProfiles([]savedConnection{validSavedProfile("A","127.0.0.2:102")},in);err==nil||!strings.Contains(err.Error(),"未导入任何"){t.Fatal(err)}
	if _,err=decodeProfileExport([]byte(`{"version":2,"profiles":[]}`));err==nil{t.Fatal("unknown version accepted")}
	if _,err=decodeProfileExport([]byte(`{"version":1,"profiles":[],"extra":true}`));err==nil{t.Fatal("unknown field accepted")}
	if _,err=decodeProfileExport(append(data,[]byte("{}")...));err==nil{t.Fatal("trailing JSON accepted")}
}
func TestProfileImportRejectsInvalidConfig(t *testing.T){
	p:=validSavedProfile("broken","not-a-host")
	if _,err:=encodeProfileExport([]savedConnection{p});err==nil{t.Fatal("invalid config exported")}
}
