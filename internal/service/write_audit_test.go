package service

import (
	"context"
	"testing"

	"s7-ai-studio/internal/simulator"
)

func TestAuditWriteRejectsInputAndCancelledRequest(t *testing.T){
	srv,target:=peer(t,simulator.Fault{})
	c:=newController(t,Options{})
	connect(t,c,target)
	req:=WriteRequest{Point:Point{"IB0","BYTE",1},Value:"1",Generation:c.Snapshot().Generation}
	if err:=c.Write(context.Background(),req,true);err==nil{t.Fatal("input area write accepted")}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	req.Point=point
	if err:=c.Write(ctx,req,true);err==nil{t.Fatal("cancelled write accepted")}
	if srv.Stats().Writes!=0{t.Fatal("invalid request reached PLC")}
}
