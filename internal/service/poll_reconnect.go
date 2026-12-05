package service

import (
	"context"
	"fmt"
	"time"

	"s7-ai-studio/internal/device"
)

// Only polling intent is retained; write requests and values are never stored.
type pollRecovery struct {
	ctx,wait context.Context
	cancel context.CancelFunc
	cfg Config
	points []Point
	interval time.Duration
	attempt *session // protected by Controller.mu
}

func (c *Controller) SetAutoReconnect(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed { return }
	c.snap.AutoReconnect=enabled
	if !enabled { c.cancelRecoveryLocked() }
	c.snap.Revision++
}

// cancelRecoveryLocked must be called under c.mu for explicit stop, disconnect,
// manual connect, ReadEach and close. It never cancels a healthy session.
func (c *Controller) cancelRecoveryLocked() {
	if r:=c.pollRecovery;r!=nil {
		r.cancel()
		if r.attempt!=nil && c.s==r.attempt && c.snap.State=="connecting" {
			r.attempt.cancel()
		}
	}
	c.pollRecovery=nil
	c.snap.Reconnecting=false
}

// Called only by the failed polling worker after its read returned and released
// the operation gate. The intent token prevents a stale worker from reconnecting
// after a manual action; connect and startPolling recheck it under the lock.
func (c *Controller) recoverPolling(r *pollRecovery,generation uint64) {
	c.mu.Lock()
	if r==nil || c.closed || c.pollRecovery!=r || !c.snap.AutoReconnect ||
		c.snap.Generation!=generation || c.snap.State!="error" || r.wait.Err()!=nil {
		c.mu.Unlock()
		return
	}
	c.snap.Reconnecting=true
	c.logLocked(LogWarning,LogPolling,"轮询通讯中断，准备自动重连（仅恢复读取）","",device.Event{})
	c.mu.Unlock()
	resumed:=false
	defer func(){
		if resumed { return }
		c.mu.Lock()
		if c.pollRecovery==r && c.snap.Reconnecting {
			c.cancelRecoveryLocked()
			c.snap.Revision++
		}
		c.mu.Unlock()
	}()
	for i,delay:=range []time.Duration{time.Second,2*time.Second,4*time.Second,8*time.Second,16*time.Second,30*time.Second} {
		timer:=time.NewTimer(delay)
		select {
		case <-r.wait.Done():timer.Stop();return
		case <-timer.C:
		}
		c.mu.Lock()
		active:=!c.closed && c.pollRecovery==r && c.snap.AutoReconnect && c.snap.State=="error"
		if active { c.logLocked(LogInfo,LogPolling,fmt.Sprintf("自动重连第 %d 次",i+1),"",device.Event{}) }
		c.mu.Unlock()
		if !active { return }
		if err:=c.connect(r.ctx,r.cfg,r);err!=nil {
			if r.wait.Err()!=nil { return }
			continue
		}
		if err:=c.startPolling(r.ctx,r.points,r.interval,r);err!=nil { return }
		resumed=true
		c.mu.Lock()
		if c.pollRecovery==r { c.logLocked(LogInfo,LogPolling,"自动重连成功，已恢复只读轮询","",device.Event{}) }
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	if c.pollRecovery==r { c.logLocked(LogWarning,LogPolling,"自动重连次数已达上限，请人工检查","",device.Event{}) }
	c.mu.Unlock()
}
