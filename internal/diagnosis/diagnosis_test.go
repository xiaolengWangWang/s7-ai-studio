package diagnosis

import (
	"strings"
	"testing"

	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
)
func TestAnalyzeConnectionStages(t *testing.T){
	s:=service.Snapshot{State:"error",ConnectionDiagnosis:service.ConnectionDiagnosis{Generation:1,TCP:service.DiagnosticStage{State:service.StagePass},COTP:service.DiagnosticStage{State:service.StageFail,Evidence:"COTP reject"}}}
	got:=Analyze(s)
	if len(got)==0||got[0].Code!="cotp-tsap"||!strings.Contains(Format(got),"TSAP"){t.Fatalf("%+v",got)}
}
func TestAnalyzePointReturnCode(t *testing.T){
	// S7 response carrying a 0x05 item error; parser must find the actual code.
	raw:=[]byte{3,0,0,22,2,0xf0,0x80,0x32,3,0,0,0,1,0,2,0,1,0,0,5,1,0x05}
	s:=service.Snapshot{State:"connected",Packets:[]device.Event{{Dir:device.DirRX,Status:device.StatusSuccess,Operation:"WRITE",Raw:raw}}}
	got:=Analyze(s)
	found:=false;for _,f:=range got{if f.Code=="s7-item-05"{found=true}}
	if !found{t.Fatalf("%+v",got)}
}
func TestAnalyzeDoesNotOverclaimUnknownHandshake(t *testing.T){
	s:=service.Snapshot{State:"connected",ConnectionDiagnosis:service.ConnectionDiagnosis{Generation:1,TCP:service.DiagnosticStage{State:service.StagePass},COTP:service.DiagnosticStage{State:service.StageUnknown},PDU:service.DiagnosticStage{State:service.StageUnknown}}}
	got:=Analyze(s)
	if len(got)==0||got[0].Confidence!="LOW"{t.Fatalf("%+v",got)}
}
func TestAnalyzeWriteChangedAndRecordLoss(t *testing.T){
	s:=service.Snapshot{State:"connected",RecordError:"disk full",Dropped:3,ControlVerification:&service.ControlVerification{State:service.VerificationChanged,Address:"DB1.DBD0",Target:"42",Detail:"later value changed"}}
	got:=Analyze(s)
	codes:=map[string]bool{};for _,f:=range got{codes[f.Code]=true}
	if !codes["write-changed"]||!codes["record-incomplete"]{t.Fatalf("%+v",got)}
}
func TestAnalyzeTimeoutDoesNotTreatTXAsTimeout(t *testing.T){
	s:=service.Snapshot{State:"connected",Packets:[]device.Event{{Dir:device.DirTX,Status:device.StatusTimeout,Operation:"READ"}}}
	got:=Analyze(s)
	for _,f:=range got{if f.Code=="request-timeout"{t.Fatal("TX timeout should not be counted as response timeout")}}
}

func TestAnalyzeUnclassifiedErrorAndConnectionLoss(t *testing.T){
	connection:=service.Snapshot{State:"error",Packets:[]device.Event{{Dir:device.DirRX,Status:device.StatusConnectionError,Operation:"READ"}}}
	got:=Analyze(connection);found:=false;for _,f:=range got{if f.Code=="connection-loss"{found=true}}
	if !found{t.Fatalf("connection loss missing: %+v",got)}
	unknown:=service.Snapshot{State:"error",LastError:"unexpected driver error"}
	got=Analyze(unknown);found=false;for _,f:=range got{if f.Code=="unclassified-error"{found=true}}
	if !found{t.Fatalf("unclassified error missing: %+v",got)}
}
