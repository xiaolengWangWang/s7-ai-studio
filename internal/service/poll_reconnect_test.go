package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/s7"
)

type reconnectDriver struct {
	fail bool
	closed atomic.Bool
	reads,writes atomic.Int32
}
func(d *reconnectDriver) Capabilities() device.Capabilities {return device.Capabilities{Protocol:device.ProtocolS7TCP}}
func(d *reconnectDriver) Close()error {d.closed.Store(true);return nil}
func(d *reconnectDriver) IsClosed()bool{return d.closed.Load()}
func(d *reconnectDriver) Read(ctx context.Context,a []device.Address)([]device.ReadResult,error){
	d.reads.Add(1)
	if d.fail {d.closed.Store(true);return nil,errors.New("simulated connection loss")}
	return []device.ReadResult{{Address:a[0],Quality:"GOOD",Value:device.Value{Type:"DINT",Integer:"42"},Time:time.Now()}},nil
}
func(d *reconnectDriver) Write(context.Context,device.Address,device.Value)(device.WriteResult,error){
	d.writes.Add(1)
	return device.WriteResult{},errors.New("unexpected write")
}
func TestReadOnlyPollingReconnect(t *testing.T){
	first,second:=&reconnectDriver{fail:true},&reconnectDriver{}
	var calls atomic.Int32
	c:=newController(t,Options{Dial:func(context.Context,string,s7.Options)(device.Driver,error){
		if calls.Add(1)==1{return first,nil};return second,nil
	}})
	connect(t,c,"127.0.0.1:102")
	gen:=c.Snapshot().Generation
	c.SetAutoReconnect(true)
	if err:=c.StartPolling(context.Background(),[]Point{point},100*time.Millisecond);err!=nil{t.Fatal(err)}
	until(t,func()bool{s:=c.Snapshot();return s.State=="connected"&&s.Polling&&s.Generation>gen&&len(s.Results)==1})
	if calls.Load()!=2||first.writes.Load()!=0||second.writes.Load()!=0{t.Fatal("reconnect repeated or wrote")}
	c.StopPolling()
}
func TestManualDisconnectCancelsReconnect(t *testing.T){
	var calls atomic.Int32
	c:=newController(t,Options{Dial:func(context.Context,string,s7.Options)(device.Driver,error){
		calls.Add(1);return &reconnectDriver{fail:true},nil
	}})
	connect(t,c,"127.0.0.1:102")
	c.SetAutoReconnect(true)
	if err:=c.StartPolling(context.Background(),[]Point{point},100*time.Millisecond);err!=nil{t.Fatal(err)}
	until(t,func()bool{return c.Snapshot().Reconnecting})
	if err:=c.Disconnect();err!=nil{t.Fatal(err)}
	time.Sleep(1200*time.Millisecond)
	if s:=c.Snapshot();s.State!="disconnected"||s.Reconnecting||calls.Load()!=1{t.Fatalf("reconnect after manual disconnect: %+v",s)}
}

func TestStopPollingCancelsReconnect(t *testing.T){
	var calls atomic.Int32
	c:=newController(t,Options{Dial:func(context.Context,string,s7.Options)(device.Driver,error){calls.Add(1);return &reconnectDriver{fail:true},nil}})
	connect(t,c,"127.0.0.1:102")
	c.SetAutoReconnect(true)
	if err:=c.StartPolling(context.Background(),[]Point{point},100*time.Millisecond);err!=nil{t.Fatal(err)}
	until(t,func()bool{return c.Snapshot().Reconnecting})
	c.StopPolling()
	time.Sleep(1200*time.Millisecond)
	if s:=c.Snapshot();s.Reconnecting||s.Polling||calls.Load()!=1{t.Fatalf("stopped poll attempted recovery: %+v",s)}
}
