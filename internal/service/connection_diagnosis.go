package service

import (
	"errors"
	"fmt"
	"net"
	"time"

	"s7-ai-studio/internal/device"
)

const (
	StageNotRun = "NOT_RUN"
	StageRunning = "RUNNING"
	StagePass = "PASS"
	StageFail = "FAIL"
	StageUnknown = "UNKNOWN"
)

type DiagnosticStage struct {
	State string
	Evidence string
	Advice string
	ConnectionID string
	RequestID uint64
	RTT time.Duration
}

type ConnectionDiagnosis struct {
	Generation uint64
	Target, Family string
	Started, Finished time.Time
	LocalTSAP,RemoteTSAP uint16
	PDULength int
	TCP,COTP,PDU DiagnosticStage
}

func newConnectionDiagnosis(cfg Config, info ConnectionInfo, generation uint64) ConnectionDiagnosis {
	return ConnectionDiagnosis{Generation:generation,Target:cfg.Target,Family:cfg.Family,
		Started:time.Now(),LocalTSAP:info.LocalTSAP,RemoteTSAP:info.RemoteTSAP,
		TCP:DiagnosticStage{State:StageRunning},COTP:DiagnosticStage{State:StageNotRun},PDU:DiagnosticStage{State:StageNotRun}}
}

// Only events delivered by the current dial observer are accepted by the caller.
func (d *ConnectionDiagnosis) observe(e device.Event) {
	if d.Generation==0 || !d.Finished.IsZero() { return }
	var stage *DiagnosticStage
	switch e.Operation {
	case "CONNECT":
		stage=&d.COTP
		d.TCP=DiagnosticStage{State:StagePass,Evidence:"TCP 已建立；观察到 COTP 握手事件"}
	case "SETUP":
		stage=&d.PDU
		d.TCP=DiagnosticStage{State:StagePass,Evidence:"TCP 已建立；观察到 S7 PDU 协商事件"}
	default:return
	}
	stage.ConnectionID,stage.RequestID=e.ConnectionID,e.RequestID
	if e.Dir==device.DirTX {
		stage.State=StageRunning
		stage.Evidence="已发送请求"
		return
	}
	if e.Dir!=device.DirRX {return}
	stage.RTT=e.RTT
	stage.State=StagePass
	stage.Evidence=fmt.Sprintf("收到 %d 字节 · %s",len(e.Raw),e.Status)
	if e.Status!=device.StatusSuccess {
		stage.State=StageFail
		if e.Error!="" {stage.Evidence+=" · "+e.Error}
	}
}

func (d *ConnectionDiagnosis) finish(err error,pdu int) {
	d.Finished=time.Now()
	d.PDULength=pdu
	if err==nil {
		if d.TCP.State!=StagePass {d.TCP=DiagnosticStage{State:StageUnknown,Evidence:"驱动报告连接成功，但未提供 TCP 握手证据"}}
		for _,stage:=range []*DiagnosticStage{&d.COTP,&d.PDU}{
			if stage.State!=StagePass {stage.State=StageUnknown;stage.Evidence="驱动未提供完整握手证据"}
		}
		return
	}
	var stage *DiagnosticStage
	switch {
	case d.PDU.State!=StageNotRun:
		stage=&d.PDU
		stage.Advice="核对经典 S7 TCP 服务、连接资源及 PDU 协商响应。"
	case d.COTP.State!=StageNotRun:
		stage=&d.COTP
		stage.Advice="核对设备型号、Rack/Slot、Local/Remote TSAP 与网关配置。"
	default:
		stage=&d.TCP
		stage.Advice="核对目标 IP、端口、路由、防火墙及设备服务。"
		// Absence of a COTP event is not proof of a TCP failure.
		var op *net.OpError
		if !errors.As(err,&op) || op.Op!="dial" {
			stage.State=StageUnknown
			stage.Evidence="无握手记录，无法确定失败阶段："+err.Error()
			return
		}
	}
	stage.State=StageFail
	stage.Evidence=err.Error()
}
