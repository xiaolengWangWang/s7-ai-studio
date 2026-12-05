package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/service"
)

func connectionDiagnosisText(s service.Snapshot) string {
	d:=s.ConnectionDiagnosis
	if d.Generation==0 {return "当前没有连接尝试记录。请先连接设备，再查看本报告。"}
	var b strings.Builder
	fmt.Fprintf(&b,"目标：%s · %s\n会话代次：%d\nLocal / Remote TSAP：0x%04X → 0x%04X\n",d.Target,d.Family,d.Generation,d.LocalTSAP,d.RemoteTSAP)
	if d.PDULength>0 {fmt.Fprintf(&b,"协商 PDU：%d 字节\n",d.PDULength)}
	if !d.Finished.IsZero(){fmt.Fprintf(&b,"连接耗时：%.1f ms\n",float64(d.Finished.Sub(d.Started).Microseconds())/1000)}
	for _,x:=range []struct{name string;stage service.DiagnosticStage}{{"TCP 网络连接",d.TCP},{"COTP / TSAP 握手",d.COTP},{"S7 PDU 协商",d.PDU}} {
		fmt.Fprintf(&b,"\n%s：%s\n%s\n",x.name,x.stage.State,x.stage.Evidence)
		if x.stage.RequestID!=0 {fmt.Fprintf(&b,"请求 #%d · 响应 %s\n",x.stage.RequestID,x.stage.RTT)}
		if x.stage.Advice!="" {fmt.Fprintf(&b,"建议：%s\n",x.stage.Advice)}
	}
	fmt.Fprintf(&b,"\n当前连接：%s\n",s.State)
	good,bad:=0,0
	for _,r:=range s.Results {if r.Quality=="GOOD"{good++}else{bad++}}
	if len(s.Results)==0 {b.WriteString("点位读取：暂无数据\n")} else {fmt.Fprintf(&b,"最近读取：正常 %d · 非正常 %d\n",good,bad)}
	if s.LastError!="" {fmt.Fprintf(&b,"最近错误：%s\n",s.LastError)}
	b.WriteString("\n证据仅来自当前连接尝试及最近读取结果，不会额外连接或发送控制指令。TSAP 只显示请求配置，不代表 PLC 侧已验证所有参数。")
	return b.String()
}
func (d *Desktop) showConnectionDiagnosis(){
	report:=widget.NewLabel(connectionDiagnosisText(d.controller.Snapshot()))
	report.Wrapping=fyne.TextWrapWord
	report.Selectable=true
	refresh:=widget.NewButton("刷新证据",func(){report.SetText(connectionDiagnosisText(d.controller.Snapshot()))})
	copyBtn:=widget.NewButton("复制报告",func(){d.app.Clipboard().SetContent(report.Text)})
	content:=container.NewBorder(container.NewHBox(refresh,copyBtn),nil,nil,nil,container.NewVScroll(report))
	popup:=dialog.NewCustom("分阶段通讯诊断","关闭",content,d.win)
	popup.Resize(settingsDialogSize(d.win.Canvas().Size(),760,540))
	popup.Show()
}
