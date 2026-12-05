package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
)

func (d *Desktop) selectedResult() (device.ReadResult, bool) {
	i := d.selectedResultRow
	if i < 0 || i >= len(d.snapshot.Results) || d.snapshot.Results[i].Address != d.selectedResultAddress {
		return device.ReadResult{}, false
	}
	return d.snapshot.Results[i], true
}

func (d *Desktop) effectiveControlPoint() (service.Point, error) {
	if d.controlPoint != nil {
		if d.controlGeneration != d.snapshot.Generation {
			return service.Point{}, fmt.Errorf("连接已变化，请重新选择控制点位")
		}
		return *d.controlPoint, nil
	}
	points, err := d.points()
	if err != nil {
		return service.Point{}, err
	}
	if len(points) != 1 || strings.TrimSpace(points[0].Address) == "" {
		return service.Point{}, fmt.Errorf("请选择单个读取地址，或在结果表中选点控制")
	}
	return points[0], nil
}

func (d *Desktop) stageSelectedControl() {
	r, ok := d.selectedResult()
	s := d.controller.Snapshot()
	if !ok || r.Quality != "GOOD" || s.State != "connected" || s.Generation != d.snapshot.Generation || d.busy != 0 {
		return
	}
	a := r.Address
	address := a.Original
	if address == "" {
		address = a.String()
	}
	kind := a.Type
	if kind == "STRING" {
		kind = device.DataType(fmt.Sprintf("STRING[%d]", a.StringLength))
	}
	d.controlPoint = &service.Point{Address: address, Type: kind, Count: a.Count}
	d.controlGeneration = s.Generation
	// Staging a point never authorizes or performs a write. Clear any value
	// and permission from the previous target, without changing read inputs.
	d.allowWrite.SetChecked(false)
	d.writeValue.SetText("")
	d.updateControls()
}

func (d *Desktop) useReadControl() {
	d.controlPoint = nil
	d.controlGeneration = 0
	d.allowWrite.SetChecked(false)
	d.writeValue.SetText("")
	d.updateControls()
}

func (d *Desktop) showSelectedResult() {
	_, ok := d.selectedResult()
	if !ok {
		return
	}
	r := d.rows[d.selectedResultRow]
	lines := make([]string, len(resultHeads))
	for i, h := range resultHeads {
		lines[i] = h + "：" + r[i]
	}
	if m, ok := d.meta[pointKey(r[0])]; ok {
		lines = append(lines, "标准化名称："+m.Standard, "期望值："+m.Expected, fmt.Sprintf("点表行：%d", m.Row))
	}
	dialog.ShowInformation("点位结果", strings.Join(lines, "\n"), d.win)
}

func (d *Desktop) refreshControlActions(ready, idle bool) {
	r, selected := d.selectedResult()
	enable(d.resultDetailBtn, selected)
	enable(d.useSelectedBtn, ready && idle && selected && r.Quality == "GOOD")
	enable(d.useReadBtn, d.controlPoint != nil && idle)
	p, err := d.effectiveControlPoint()
	label := "请选择单个读取地址或选点控制"
	isBool, isString := false, false
	if err == nil {
		label = fmt.Sprintf("%s · %s × %d", p.Address, p.Type, p.Count)
		if d.controlPoint != nil {
			label = "已选点：" + label
		} else {
			label = "读取地址：" + label
		}
		isBool = p.Type == "BOOL" && p.Count == 1
		isString = strings.HasPrefix(string(p.Type), "STRING[") && p.Count == 1
	}
	setText(d.controlTarget, label, widget.MediumImportance)
	visible(d.boolTrueBtn, isBool)
	visible(d.boolFalseBtn, isBool)
	enable(d.boolTrueBtn, ready && idle)
	enable(d.boolFalseBtn, ready && idle)
	enabled := ready && idle && d.allowWrite.Checked && err == nil && (d.writeValue.Text != "" || isString)
	enable(d.writeBtn, enabled)
	visible(d.writeStatusScroll, d.allowWrite.Checked || d.snapshot.WriteResult != nil)
}
