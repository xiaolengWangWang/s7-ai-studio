package ui

import (
	"strings"
	"testing"
	"time"

	"s7-ai-studio/internal/device"
)
func TestTrendDedupAndQuality(t *testing.T){
	a,_:=device.ParseAddress("DB1.DBD0","DINT",1)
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
	a,_:=device.ParseAddress("DB1.DBD0","DINT",1)
	b:=&trendBuffer{series:make(map[device.Address][]trendSample)}
	at:=time.Now()
	for i:=0;i<maxTrendSamples+10;i++{b.appendResults([]device.ReadResult{{Address:a,Quality:"GOOD",Time:at.Add(time.Duration(i)*time.Second),Value:device.Value{Type:"DINT",Integer:"1"}}})}
	if len(b.series[a])!=maxTrendSamples{t.Fatal("unbounded buffer")}
}
