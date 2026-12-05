package ui

import (
	"strings"
	"testing"
	"time"

	"s7-ai-studio/internal/device"
)
func TestTrendDedupAndQuality(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBB0","DINT",1)
	at:=time.Now()
	b:=&trendBuffer{generation:1,target:"demo",series:make(map[device.Address][]trendSample)}
	r:=device.ReadResult{Address:a,Quality:"GOOD",Time:at,Value:device.Value{Type:"DINT",Integer:"0"}}
	b.appendResults([]device.ReadResult{r,r})
	r.Time=at.Add(time.Second);r.Value.Integer="-2";b.appendResults([]device.ReadResult{r})
	r.Time=at.Add(2*time.Second);r.Quality="BAD";b.appendResults([]device.ReadResult{r})
	s:=b.series[a];lo,hi,avg,n:=trendStats(s)
	if len(s)!=3||n!=2||lo!=-2||hi!=0||avg!=-1||s[2].Valid{t.Fatalf("samples %+v",s)}
	if data:=trendCSV(b,a);!strings.Contains(data,"GOOD,0")||!strings.Contains(data,"GOOD,-2")||!strings.Contains(data,"BAD,"){t.Fatal(data)}
}
func TestTrendBounded(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBB0","DINT",1)
	b:=&trendBuffer{series:make(map[device.Address][]trendSample)}
	at:=time.Now()
	for i:=0;i<maxTrendSamples+10;i++{b.appendResults([]device.ReadResult{{Address:a,Quality:"GOOD",Time:at.Add(time.Duration(i)*time.Second),Value:device.Value{Type:"DINT",Integer:"1"}}})}
	if len(b.series[a])!=maxTrendSamples{t.Fatal("unbounded buffer")}
}

func TestTrendOverlayCompatibilityAndCSV(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBB0","REAL",1);b,_:=device.ParseAddress("DB1.DBB4","REAL",1);c,_:=device.ParseAddress("DB1.DBD8","DINT",1);d,_:=device.ParseAddress("DB1.DBD12","REAL",1);unknown,_:=device.ParseAddress("DB1.DBD16","REAL",1)
	now:=time.Now();tr:=newTrendBuffer("plc",7);tr.units[a]="°C";tr.units[b]="°C";tr.units[c]="";tr.units[d]="bar"
	for _,x:=range []device.Address{a,b,c,d,unknown}{tr.appendResults([]device.ReadResult{{Address:x,Quality:"GOOD",Time:now,Value:device.Value{Type:x.Type,Real:12,Integer:"12"}}})}
	got:=trendCompatible(tr,a);if len(got)!=2||got[0]!=a||got[1]!=b{t.Fatalf("compatible %+v",got)}
	data:=trendCSVMany(tr,got);if !strings.Contains(data,"DB1.DBB0")||!strings.Contains(data,"DB1.DBB4")||strings.Contains(data,"DB1.DBD8"){t.Fatal(data)}
}
func TestHistoricalTrendUsesOnlyArchivedReadResults(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBB0","DINT",1);at:=time.Now()
	read:=device.ReadResult{Address:a,Quality:"GOOD",Time:at,Value:device.Value{Type:"DINT",Integer:"42"}}
	packets:=[]device.Event{{Time:at,Results:[]device.EventResult{{Read:&read}}},{Time:at.Add(time.Second),Results:[]device.EventResult{{Write:&device.WriteResult{}}}}}
	tr:=trendFromPackets("plc",12,packets);s:=tr.series[a]
	if len(s)!=1||s[0].Raw!="42"||tr.generation!=12{t.Fatalf("%+v",tr)}
}

func TestTrendUnknownUnitsDoNotOverlay(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBB0","REAL",1);b,_:=device.ParseAddress("DB1.DBB4","REAL",1)
	tr:=newTrendBuffer("plc",1);tr.appendResults([]device.ReadResult{{Address:a,Quality:"GOOD",Time:time.Now(),Value:device.Value{Type:"REAL",Real:1}},{Address:b,Quality:"GOOD",Time:time.Now().Add(time.Second),Value:device.Value{Type:"REAL",Real:2}}})
	if got:=trendCompatible(tr,a);len(got)!=1||got[0]!=a{t.Fatalf("unknown units must not be compared: %+v",got)}
}
