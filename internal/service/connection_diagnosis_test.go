package service

import (
	"context"
	"errors"
	"net"
	"testing"

	"s7-ai-studio/internal/simulator"
)
func TestConnectionDiagnosisUsesObservedHandshake(t *testing.T){
	c:=newController(t,Options{})
	_,target:=peer(t,simulator.Fault{})
	connect(t,c,target)
	d:=c.Snapshot().ConnectionDiagnosis
	if d.TCP.State!=StagePass||d.COTP.State!=StagePass||d.PDU.State!=StagePass||d.PDULength<64||d.COTP.RequestID==0||d.PDU.RequestID==0{t.Fatalf("diagnosis %+v",d)}
	if err:=c.Disconnect();err!=nil{t.Fatal(err)}
	if c.Snapshot().ConnectionDiagnosis.Generation!=0{t.Fatal("stale handshake retained")}
}
func TestDiagnosisDoesNotInferTCPFailureWithoutEvidence(t *testing.T){
	cfg:=DefaultConfig()
	cfg.Target="127.0.0.1:102"
	d:=newConnectionDiagnosis(cfg,ConnectionInfo{},1)
	d.finish(errors.New("driver failure"),0)
	if d.TCP.State!=StageUnknown||d.COTP.State!=StageNotRun{t.Fatal(d)}
	d=newConnectionDiagnosis(cfg,ConnectionInfo{},2)
	d.finish(&net.OpError{Op:"dial",Net:"tcp",Err:context.DeadlineExceeded},0)
	if d.TCP.State!=StageFail||d.PDU.State!=StageNotRun{t.Fatal(d)}
}
