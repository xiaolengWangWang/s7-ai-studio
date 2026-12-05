package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/diagnosis"
	"s7-ai-studio/internal/service"
)

func smartDiagnosisText(s service.Snapshot)string{return diagnosis.Format(diagnosis.Analyze(s))}
func(d *Desktop) showSmartDiagnosis(){
	report:=widget.NewLabel("")
	report.Wrapping=fyne.TextWrapWord
	report.Selectable=true
	refresh:=func(){report.SetText(smartDiagnosisText(d.controller.Snapshot()))}
	refreshBtn:=widget.NewButton("重新分析",refresh)
	copyBtn:=widget.NewButton("复制报告",func(){d.app.Clipboard().SetContent(report.Text)})
	content:=container.NewBorder(container.NewHBox(refreshBtn,copyBtn),nil,nil,nil,container.NewVScroll(report))
	popup:=dialog.NewCustom("智能诊断 · 本地规则","关闭",content,d.win)
	popup.Resize(settingsDialogSize(d.win.Canvas().Size(),820,620))
	refresh();popup.Show()
}
func smartDiagnosisSummary(s service.Snapshot)string{
	findings:=diagnosis.Analyze(s)
	if len(findings)==0{return "没有诊断结果"}
	return fmt.Sprintf("%d 条诊断结果 · %s",len(findings),strings.Join([]string{findings[0].Severity,findings[0].Title}," · "))
}
