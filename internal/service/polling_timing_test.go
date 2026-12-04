package service

import (
	"context"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/simulator"
	"testing"
	"time"
)

func TestPollingTimingWindowAndTimeout(t *testing.T) {
	c := &Controller{}
	response := func(n int) device.Event {
		return device.Event{Status: device.StatusSuccess, Raw: []byte{1}, RTT: time.Duration(n) * time.Millisecond}
	}
	for i := 1; i <= 100; i++ {
		c.addPollTimingLocked(response(i))
	}
	s := c.snap.PollingTiming
	if s.Samples != 100 || s.Responses != 100 || s.Latest != 100*time.Millisecond || s.Average != 50500*time.Microsecond || s.P95 != 95*time.Millisecond || s.Maximum != 100*time.Millisecond {
		t.Fatalf("stats %+v", s)
	}
	c.addPollTimingLocked(device.Event{Status: device.StatusTimeout, RTT: time.Second})
	s = c.snap.PollingTiming
	if s.Samples != 100 || s.Responses != 99 || s.Timeouts != 1 || s.Latest != 100*time.Millisecond || s.P95 != 96*time.Millisecond {
		t.Fatalf("window %+v", s)
	}
	c.addPollTimingLocked(device.Event{Status: device.StatusCancelled, RTT: time.Second})
	c.addPollTimingLocked(device.Event{Status: device.StatusParseError, Raw: []byte{1}, RTT: time.Second})
	if c.snap.PollingTiming != s {
		t.Fatal("partial or cancelled response counted")
	}
}

func TestPollingTimingTracksReadsAndResets(t *testing.T) {
	_, target := peer(t, simulator.Fault{})
	c := newController(t, Options{})
	cfg := DefaultConfig()
	cfg.Target = target
	if err := c.Connect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := c.StartPolling(context.Background(), []Point{point}, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return c.Snapshot().PollingTiming.Responses >= 2 })
	c.StopPolling()
	before := c.Snapshot().PollingTiming
	if before.Responses < 2 {
		t.Fatalf("no poll responses: %+v", before)
	}
	if err := c.Read(context.Background(), []Point{point}); err != nil {
		t.Fatal(err)
	}
	if c.Snapshot().PollingTiming != before {
		t.Fatal("manual read changed polling statistics")
	}
	if err := c.StartPolling(context.Background(), []Point{point}, time.Hour); err != nil {
		t.Fatal(err)
	}
	until(t, func() bool { return c.Snapshot().PollingTiming.Responses == 1 })
	c.StopPolling()
}
