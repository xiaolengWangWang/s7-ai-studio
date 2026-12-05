package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"s7-ai-studio/internal/device"
)

// VerificationSample is evidence at a scheduled offset after the write returns.
// Value is display text; comparisons use encoded bytes, never floating rounding.
type VerificationSample struct {
	Offset time.Duration
	Elapsed time.Duration
	Value string
	Matches bool
	Error string
}

type ControlVerification struct {
	Address string
	Target string
	Original string
	Protocol string
	State string
	Detail string
	Samples []VerificationSample
}

const (
	VerificationPending = "PENDING"
	VerificationPass = "PASS"
	VerificationMismatch = "MISMATCH"
	VerificationChanged = "CHANGED_AFTER_MATCH"
	VerificationUnknown = "UNKNOWN"
	VerificationRejected = "REJECTED"
	VerificationNotSent = "NOT_SENT"
)

func verificationOutcome(samples []VerificationSample) string {
	if len(samples) != 3 {
		return VerificationUnknown
	}
	matched := false
	all := true
	changed := false
	for _, sample := range samples {
		if sample.Error != "" {
			return VerificationUnknown
		}
		if sample.Matches {
			matched = true
		} else {
			all = false
			changed = changed || matched
		}
	}
	switch {
	case all:
		return VerificationPass
	case changed:
		return VerificationChanged
	default:
		return VerificationMismatch
	}
}

// VerifyWrite performs one logical write, not three writes. It holds the
// session operation gate through original-value read and verification so polling
// cannot interleave. No automatic restore, retry, or reconnect is performed.
func (c *Controller) VerifyWrite(ctx context.Context, req WriteRequest, approved bool) error {
	if !approved || req.Generation == 0 {
		return errors.New("写入须明确授权并绑定当前连接")
	}
	s, ctx, done, err := c.acquire(ctx, req.Generation)
	if err != nil {
		return err
	}
	defer done()
	aa, err := resolve(s.p, []Point{req.Point})
	if err != nil {
		return err
	}
	a := aa[0]
	if a.Area == device.AreaI {
		return errors.New("输入区 I/PE 不支持写入")
	}
	value, err := device.ParseValue(a, req.Value)
	if err != nil {
		return err
	}
	want, err := device.EncodeValue(a, value)
	if err != nil {
		return err
	}
	report := ControlVerification{Address:req.Point.Address, Target:device.FormatValue(value), State:VerificationPending}
	publish := func(result *device.WriteResult, rows []device.ReadResult, readback, detail string) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || c.s != s || c.snap.Generation != req.Generation {
			return
		}
		copyReport := report
		copyReport.Samples = append([]VerificationSample(nil), report.Samples...)
		c.snap.ControlVerification = &copyReport
		c.snap.WriteResult = result
		c.snap.Readback = readback
		c.snap.LastError = detail
		if len(rows) > 0 {
			c.snap.Results = rows
		}
		c.snap.Revision++
	}
	logEvidence := func(level LogLevel, message, kind string, write bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || c.s != s {
			return
		}
		packet := s.lastRead
		if write {
			packet = s.lastWrite
		}
		c.logLocked(level, LogWrite, message, kind, packet)
	}
	readValue := func() ([]device.ReadResult, []byte, string, error) {
		c.mu.Lock()
		s.lastRead = device.Event{}
		c.mu.Unlock()
		rows, e := s.d.Read(ctx, []device.Address{a})
		if e != nil {
			return rows, nil, "", e
		}
		if len(rows) != 1 || rows[0].Quality != "GOOD" {
			return rows, nil, "", errors.New("未取得有效点位读数")
		}
		raw, e := device.EncodeValue(a, rows[0].Value)
		return rows, raw, device.FormatValue(rows[0].Value), e
	}
	publish(nil,nil,"","")
	_, _, original, err := readValue()
	if err != nil {
		report.State, report.Detail = VerificationNotSent, "原值读取失败，未发送写入："+err.Error()
		publish(nil,nil,"无法确认",report.Detail)
		logEvidence(LogWarning,report.Detail,"WRITE_PRECHECK",false)
		c.failure(s,err)
		return errors.New(report.Detail)
	}
	report.Original = original
	logEvidence(LogInfo,"控制前原值 "+report.Address+" · "+original,"WRITE_PRECHECK",false)
	if err := ctx.Err(); err != nil {
		report.State, report.Detail = VerificationNotSent, "操作已取消，未发送写入"
		publish(nil,nil,"无法确认",report.Detail)
		return err
	}
	c.mu.Lock()
	s.lastWrite = device.Event{}
	c.mu.Unlock()
	result, writeErr := s.d.Write(ctx, a, value)
	report.Protocol = result.State
	started := time.Now()
	level := LogInfo
	if writeErr != nil || result.State != "CONFIRMED" {
		level = LogWarning
	}
	logEvidence(level,"写入 "+report.Address+" · "+result.State,"WRITE",true)
	if result.State != "CONFIRMED" || writeErr != nil {
		report.State = VerificationUnknown
		if result.State == "REJECTED" {
			report.State = VerificationRejected
		}
		report.Detail = "协议写入 "+result.State+"；不自动重发"
		if writeErr != nil {
			report.Detail += " · "+writeErr.Error()
		}
		publish(&result,nil,"无法确认",report.Detail)
		if writeErr != nil {
			c.failure(s,writeErr)
		}
		return errors.Join(writeErr,errors.New(report.Detail))
	}
	publish(&result,nil,"验证中","")
	var last []device.ReadResult
	var sampleErr error
	for _, offset := range []time.Duration{0,200*time.Millisecond,time.Second} {
		if wait := offset-time.Since(started); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		if err := ctx.Err(); err != nil {
			sampleErr = err
			break
		}
		rows, got, display, err := readValue()
		sample := VerificationSample{Offset:offset,Elapsed:time.Since(started),Value:display}
		if err != nil {
			sample.Error = err.Error()
			sampleErr = err
		} else {
			sample.Matches = bytes.Equal(want,got)
		}
		if len(rows) > 0 {
			last = rows
		}
		report.Samples = append(report.Samples,sample)
		msg := fmt.Sprintf("写入后读回 %s · %d ms（完成 %d ms） · %s",report.Address,offset.Milliseconds(),sample.Elapsed.Milliseconds(),display)
		level := LogInfo
		if err != nil || !sample.Matches {
			level = LogWarning
			if err != nil { msg += " · "+err.Error() } else { msg += " · 不一致" }
		}
		logEvidence(level,msg,"WRITE_READBACK",false)
		publish(&result,last,"验证中","")
		if err != nil {
			break
		}
	}
	report.State = verificationOutcome(report.Samples)
	readback := "无法确认"
	switch report.State {
	case VerificationPass:
		readback,report.Detail = "一致","三次读回均与目标一致"
	case VerificationChanged:
		readback,report.Detail = "不一致","曾读回目标值，后续读数变化；可能被其他逻辑修改"
	case VerificationMismatch:
		readback,report.Detail = "不一致","读回未持续与目标一致"
	default:
		report.Detail = "回读证据不完整，无法确认"
	}
	if report.State == VerificationPass {
		publish(&result,last,readback,"")
		logEvidence(LogInfo,report.Detail,"WRITE_VERIFY",false)
		return nil
	}
	publish(&result,last,readback,report.Detail)
	logEvidence(LogWarning,report.Detail,"WRITE_VERIFY",false)
	if sampleErr != nil {
		c.failure(s,sampleErr)
	}
	return errors.Join(sampleErr,errors.New(report.Detail))
}
