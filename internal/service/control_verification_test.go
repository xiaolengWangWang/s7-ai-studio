package service

import (
	"context"
	"testing"
	"time"

	"s7-ai-studio/internal/simulator"
)

func TestVerifyWriteOneWriteThreeReadbacks(t *testing.T) {
	srv,target := peer(t,simulator.Fault{})
	c := newController(t,Options{})
	connect(t,c,target)
	req := WriteRequest{Point:point,Value:"123",Generation:c.Snapshot().Generation}
	if err := c.VerifyWrite(context.Background(),req,true); err != nil { t.Fatal(err) }
	s := c.Snapshot()
	r := s.ControlVerification
	if r == nil || r.State != VerificationPass || r.Original != "42" || r.Target != "123" || len(r.Samples) != 3 || srv.Stats().Writes != 1 || s.Readback != "一致" {
		t.Fatalf("verification failed: %+v",r)
	}
	for i,offset := range []time.Duration{0,200*time.Millisecond,time.Second} {
		sample := r.Samples[i]
		if sample.Offset != offset || !sample.Matches || sample.Elapsed < offset {
			t.Fatalf("bad evidence %+v",sample)
		}
	}
	r.Samples[0].Value = "tampered"
	if c.Snapshot().ControlVerification.Samples[0].Value != "123" {
		t.Fatal("snapshot aliases verification state")
	}
}
func TestVerifyWritePrecheckFailureNeverWrites(t *testing.T) {
	srv,target := peer(t,simulator.Fault{RejectArea:"M"})
	c := newController(t,Options{})
	connect(t,c,target)
	req := WriteRequest{Point:Point{"MD0","DINT",1},Value:"123",Generation:c.Snapshot().Generation}
	if err := c.VerifyWrite(context.Background(),req,true); err == nil { t.Fatal("precheck accepted") }
	r := c.Snapshot().ControlVerification
	if r == nil || r.State != VerificationNotSent || srv.Stats().Writes != 0 {
		t.Fatalf("unexpected report %+v",r)
	}
}
func TestVerifyWriteUnknownNeverRetries(t *testing.T) {
	srv,target := peer(t,simulator.Fault{DropWriteAck:true})
	c := newController(t,Options{})
	connect(t,c,target)
	if err := c.VerifyWrite(context.Background(),WriteRequest{point,"99",c.Snapshot().Generation},true); err == nil { t.Fatal("expected unknown") }
	r := c.Snapshot().ControlVerification
	if r == nil || r.State != VerificationUnknown || srv.Stats().Writes != 1 {
		t.Fatalf("unknown outcome %+v",r)
	}
}
func TestVerificationOutcome(t *testing.T) {
	for _, tc := range []struct{ samples []VerificationSample; want string }{
		{[]VerificationSample{{Matches:true},{Matches:true},{Matches:true}},VerificationPass},
		{[]VerificationSample{{Matches:true},{Matches:false},{Matches:true}},VerificationChanged},
		{[]VerificationSample{{Matches:false},{Matches:true},{Matches:true}},VerificationMismatch},
		{[]VerificationSample{{Matches:true},{Error:"timeout"}},VerificationUnknown},
		{[]VerificationSample{{Matches:true},{Matches:true},{Error:"timeout"}},VerificationUnknown},
	} {
		if got:=verificationOutcome(tc.samples);got!=tc.want { t.Errorf("%+v: %s != %s",tc.samples,got,tc.want) }
	}
}
