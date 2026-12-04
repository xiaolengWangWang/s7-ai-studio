package service

import (
	"context"
	"errors"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/recorder"
	"s7-ai-studio/internal/s7"
	"s7-ai-studio/internal/simulator"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLogSnapshotAndArchive(t *testing.T) {
	c := newController(t, Options{})
	_, target := peer(t, simulator.Fault{})
	connect(t, c, target)
	if err := c.Read(context.Background(), []Point{point}); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	id := c.s.id
	for i := 0; i < 310; i++ {
		c.logLocked(LogInfo, LogSystem, "test", "", device.Event{})
	}
	c.mu.Unlock()
	snap := c.Snapshot()
	if len(snap.Logs) != 300 || snap.Logs[0].ID >= snap.Logs[299].ID {
		t.Fatalf("bounded IDs: %+v", snap.Logs)
	}
	snap.Logs[0].Message = "changed"
	if c.Snapshot().Logs[0].Message == "changed" {
		t.Fatal("snapshot aliases logs")
	}
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	events, err := c.rec.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, event := range events {
		kinds[event.Kind] = true
	}
	if !kinds[recorder.EventConnect] || !kinds["CONNECT_CONFIG"] || !kinds["SESSION_END"] {
		t.Fatalf("events: %+v", events)
	}
}

func TestReadAndWriteLogsLinkTheirResponseTimes(t *testing.T) {
	c := newController(t, Options{})
	_, target := peer(t, simulator.Fault{})
	connect(t, c, target)
	if err := c.Read(context.Background(), []Point{point}); err != nil {
		t.Fatal(err)
	}
	if err := c.Write(context.Background(), WriteRequest{Point: point, Value: "123", Generation: c.Snapshot().Generation}, true); err != nil {
		t.Fatal(err)
	}
	s := c.Snapshot()
	matched := make(map[string]uint64)
	for _, log := range s.Logs {
		if log.Category != LogRead && log.Category != LogWrite {
			continue
		}
		for _, packet := range s.Packets {
			if packet.Dir != device.DirRX || packet.ConnectionID != log.ConnectionID || packet.RequestID != log.RequestID {
				continue
			}
			key, operation := "read", "READ"
			if log.Category == LogWrite {
				if strings.HasPrefix(log.Message, "写入后读回 ") {
					key = "readback"
				} else {
					key, operation = "write", "WRITE"
				}
			}
			if packet.Operation != operation {
				t.Fatalf("log linked to wrong packet: %s → %s", log.Category, packet.Operation)
			}
			if strings.HasPrefix(log.PacketTiming, "响应时间 ") && log.PacketTiming == packetTiming(packet) {
				matched[key] = packet.RequestID
			}
		}
	}
	if matched["read"] == 0 || matched["read"] >= matched["write"] || matched["write"] >= matched["readback"] {
		t.Fatalf("could not find timed read/write/readback entries: %+v", s.Logs)
	}
	c.mu.Lock()
	id := c.s.id
	c.mu.Unlock()
	events, err := c.rec.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	archived := make(map[string]bool)
	for _, event := range events {
		switch event.Kind {
		case "CONNECT_CONFIG":
			archived[event.Kind] = strings.Contains(event.Detail, target) && strings.Contains(event.Detail, "0x0100 → 0x0102")
		case "WRITE", "WRITE_READBACK":
			archived[event.Kind] = len(event.RX) > 0 && strings.Contains(event.Analysis, "响应时间 ")
		}
	}
	if !archived["CONNECT_CONFIG"] || !archived["WRITE"] || !archived["WRITE_READBACK"] {
		t.Fatalf("expected connection and timed write archives: %+v", events)
	}
	timeout := device.Event{RequestID: 1, Dir: device.DirRX, Status: device.StatusTimeout, RTT: 250*time.Millisecond + 123*time.Microsecond}
	if got := packetTiming(timeout); got != "等待超时 250.123 ms" {
		t.Fatalf("timeout label = %q", got)
	}
	instant := device.Event{RequestID: 2, Dir: device.DirRX, Status: device.StatusSuccess, Raw: []byte{3}}
	if got := packetTiming(instant); got != "响应时间 0.000 ms" {
		t.Fatalf("sub-clock-tick response label = %q", got)
	}
}

type recoverableDriver struct{ reads atomic.Int32 }

func (d *recoverableDriver) Capabilities() device.Capabilities { return device.Capabilities{} }
func (d *recoverableDriver) Close() error                      { return nil }
func (d *recoverableDriver) IsClosed() bool                    { return false }
func (d *recoverableDriver) Write(context.Context, device.Address, device.Value) (device.WriteResult, error) {
	return device.WriteResult{}, nil
}
func (d *recoverableDriver) Read(_ context.Context, aa []device.Address) ([]device.ReadResult, error) {
	if d.reads.Add(1) == 1 {
		return nil, errors.New("temporary error")
	}
	return []device.ReadResult{{Address: aa[0], Quality: "GOOD"}}, nil
}
func TestPollingRecoversAndArchivesStopOnDisconnect(t *testing.T) {
	d := &recoverableDriver{}
	c := newController(t, Options{Dial: func(context.Context, string, s7.Options) (device.Driver, error) { return d, nil }})
	connect(t, c, "127.0.0.1:102")
	c.mu.Lock()
	id := c.s.id
	c.mu.Unlock()
	if err := c.StartPolling(context.Background(), []Point{point}, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool {
		for _, l := range c.Snapshot().Logs {
			if l.Message == "轮询读取已恢复" {
				return true
			}
		}
		return false
	})
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	events, err := c.rec.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, event := range events {
		kinds[event.Kind] = true
	}
	if !kinds[recorder.EventReadFail] || !kinds[recorder.EventReadOK] || !kinds["POLL_STOP"] || kinds[recorder.EventDisconnect] {
		t.Fatalf("events: %+v", events)
	}
}

func TestPollingLogsOneWarningWithResponseForRepeatedPointError(t *testing.T) {
	srv, target := peer(t, simulator.Fault{})
	c := newController(t, Options{})
	connect(t, c, target)
	c.mu.Lock()
	id := c.s.id
	c.mu.Unlock()
	if err := c.StartPolling(context.Background(), []Point{{Address: "DB999.DBD0", Type: "DINT", Count: 1}}, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return srv.Stats().Reads >= 3 })
	c.StopPolling()
	var warnings []LogEntry
	for _, entry := range c.Snapshot().Logs {
		if entry.Category == LogPolling && entry.Level == LogWarning {
			warnings = append(warnings, entry)
		}
	}
	if len(warnings) != 1 || warnings[0].RequestID == 0 || warnings[0].ConnectionID == "" || !strings.Contains(warnings[0].Message, "DB999.DBD0") {
		t.Fatalf("polling warning missing response or duplicated: %+v", warnings)
	}
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	events, err := c.rec.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Kind == recorder.EventReadFail && len(event.RX) > 0 && strings.Contains(event.Analysis, warnings[0].ConnectionID) &&
			strings.HasPrefix(warnings[0].PacketTiming, "响应时间 ") && strings.Contains(event.Analysis, warnings[0].PacketTiming) {
			return
		}
	}
	t.Fatalf("archive missing linked response: %+v", events)
}
