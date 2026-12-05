package ui

import (
	"context"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/pointtable"
	"s7-ai-studio/internal/service"
	"strings"
	"time"
)

var resultHeads = []string{"地址", "名称", "类型", "值", "核对", "质量", "时间", "错误"}

// The workbench puts essential values first. TSV export keeps its existing order.
var workspaceResultColumns = []int{0, 2, 3, 5, 4, 6, 1, 7}

// pointKey 让点表元数据按地址文字匹配读数，忽略大小写和空格。
func pointKey(address string) string { return strings.ToUpper(strings.TrimSpace(address)) }

func (d *Desktop) points() ([]service.Point, error) {
	n, e := number(d.count, "数量")
	if e != nil {
		return nil, e
	}
	if n < 1 || n > 65535 {
		return nil, fmt.Errorf("数量须为 1..65535")
	}
	var out []service.Point
	for _, a := range strings.Split(d.addresses.Text, ",") {
		a = strings.TrimSpace(a)
		p := service.Point{Address: a, Type: device.DataType(d.kind.Selected), Count: n}
		// 点表里的点按各自类型读一个元素；viSCADA 标识自带类型，不受“类型”下拉框影响。
		if m, ok := d.meta[pointKey(a)]; ok {
			p.Type, p.Count = m.Type, 1
			if p.Type == "" {
				if inferred, ok := device.PlatformType(a); ok {
					p.Type = inferred
				} else {
					resolved, _ := m.Resolve() // 导入时已校验
					p.Type = resolved.Type
				}
			}
		} else if t, ok := device.PlatformType(a); ok {
			p.Type = t
		}
		out = append(out, p)
	}
	return out, nil
}

// cellImportance 给核对、质量和错误列着色，其余列保持默认颜色。
func cellImportance(row []string, col int) widget.Importance {
	switch {
	case col == 4 && row[4] == pointtable.Match, col == 5 && row[5] == "GOOD":
		return widget.SuccessImportance
	case col == 4 && row[4] != "", col == 5, col == 7:
		return widget.DangerImportance
	}
	return widget.MediumImportance
}

// importTable 载入点表：地址框换成点表里的全部点，名称、单位和期望值用于显示与核对。
func (d *Desktop) importTable(name string, data []byte) error {
	t, e := pointtable.Parse(name, data)
	if e != nil {
		return e
	}
	d.pointTable = &t
	d.meta = make(map[string]pointtable.Point, len(t.Points))
	addresses := make([]string, len(t.Points))
	for i, p := range t.Points {
		d.meta[pointKey(p.Address)] = p
		addresses[i] = p.Address
	}
	d.addresses.SetText(strings.Join(addresses, ", "))
	d.count.SetText("1")
	d.refresh(d.controller.Snapshot())
	if len(t.Skipped) > 0 {
		shown := t.Skipped
		if len(shown) > 12 {
			shown = append(shown[:12:12], fmt.Sprintf("……另有 %d 行", len(t.Skipped)-12))
		}
		dialog.ShowInformation("部分行未导入", fmt.Sprintf("导入 %d 个点，跳过 %d 行：\n%s", len(t.Points), len(t.Skipped), strings.Join(shown, "\n")), d.win)
	}
	return nil
}

func (d *Desktop) clearTable() {
	d.pointTable, d.meta = nil, nil
	d.refresh(d.controller.Snapshot())
}

// copyResults 把结果表按制表符分隔复制，可直接粘贴到 Excel。
func (d *Desktop) copyResults() {
	lines := []string{strings.Join(resultHeads, "\t")}
	for _, index := range d.visibleResultRows {
		lines = append(lines, strings.Join(d.rows[index], "\t"))
	}
	d.app.Clipboard().SetContent(strings.Join(lines, "\n"))
}

func (d *Desktop) pointsPanel() fyne.CanvasObject {
	d.addresses = entry("DB1.DBD0", "如 DB1.R0, M0.7")
	d.kind = widget.NewSelect([]string{"BOOL", "BYTE", "SINT", "USINT", "WORD", "INT", "UINT", "DWORD", "DINT", "UDINT", "LWORD", "LINT", "ULINT", "REAL", "LREAL", "STRING[32]", "STRING[80]", "STRING[254]", "RAW"}, nil)
	d.kind.SetSelected("DINT")
	d.count = entry("1", "数量")
	d.interval = entry("1000", "间隔 ms")
	d.readBtn = widget.NewButtonWithIcon("读取一次", theme.ViewRefreshIcon(), func() {
		p, e := d.points()
		if e != nil {
			dialog.ShowError(e, d.win)
			return
		}
		values := d.inputValues()
		sequential := d.pointTable != nil
		d.run(func(ctx context.Context) error {
			var e error
			if sequential {
				e = d.controller.ReadEach(ctx, p)
			} else {
				e = d.controller.Read(ctx, p)
			}
			if e == nil {
				d.saveInputs(values)
			}
			return e
		})
	})
	d.readBtn.Importance = widget.HighImportance
	submit(d.addresses, d.readBtn)
	d.pollBtn = widget.NewButtonWithIcon("开始轮询", theme.MediaPlayIcon(), func() {
		p, e := d.points()
		if e != nil {
			dialog.ShowError(e, d.win)
			return
		}
		n, e := number(d.interval, "轮询间隔")
		if e != nil {
			dialog.ShowError(e, d.win)
			return
		}
		values := d.inputValues()
		d.run(func(ctx context.Context) error {
			e := d.controller.StartPolling(ctx, p, time.Duration(n)*time.Millisecond)
			if e == nil {
				d.saveInputs(values)
			}
			return e
		})
	})
	d.stopPollBtn = widget.NewButtonWithIcon("停止轮询", theme.MediaStopIcon(), func() { d.controller.StopPolling(); d.refresh(d.controller.Snapshot()) })
	d.importBtn = widget.NewButtonWithIcon("导入点表…", theme.FileIcon(), d.openTable)
	d.clearTableBtn = widget.NewButtonWithIcon("清除点表", theme.ContentClearIcon(), d.clearTable)
	d.copyResultBtn = widget.NewButtonWithIcon("复制结果", theme.ContentCopyIcon(), d.copyResults)
	d.resultDetailBtn = widget.NewButton("详情", d.showSelectedResult)
	d.resultDetailBtn.Disable()
	d.useSelectedBtn = widget.NewButton("选点控制", d.stageSelectedControl)
	d.useSelectedBtn.Disable()
	d.resultSummary = widget.NewLabel("点位 0 · 正常 0 · 异常 0 · 未知 0")
	d.resultSummary.TextStyle = fyne.TextStyle{Bold: true}
	d.tableInfo = widget.NewLabel("")
	d.tableInfo.Truncation = fyne.TextTruncateEllipsis
	d.pollingTiming = widget.NewLabel("")
	d.pollingTiming.Wrapping = fyne.TextWrapWord
	fields := container.NewBorder(nil, nil, widget.NewLabel("地址"), container.NewHBox(widget.NewLabel("类型"), d.kind, widget.NewLabel("数量"), container.NewGridWrap(fyne.NewSize(64, 34), d.count)), d.addresses)
	actions := container.NewBorder(nil, nil, container.NewHBox(d.readBtn, d.pollBtn, d.stopPollBtn, widget.NewLabel("间隔（ms）"), container.NewGridWrap(fyne.NewSize(90, 36), d.interval)), container.NewHBox(d.importBtn, d.copyResultBtn))
	d.resultSearch = entry("", "搜索地址 / 名称 / 值")
	d.resultQuality = widget.NewSelect([]string{"全部","GOOD","BAD","UNKNOWN","收藏"},nil)
	d.resultQuality.SetSelected("全部")
	d.resultFilterInfo = widget.NewLabel("")
	d.table = newResultTable(func() (int, int) { return len(d.visibleResultRows), len(resultHeads) }, func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}, func(id widget.TableCellID, o fyne.CanvasObject) {
		if id.Row<0 || id.Row>=len(d.visibleResultRows) || id.Col<0 || id.Col>=len(workspaceResultColumns) {return}
		row:=d.rows[d.visibleResultRows[id.Row]]
		col := workspaceResultColumns[id.Col]
		setText(o.(*widget.Label), row[col], cellImportance(row, col))
	})
	d.table.ShowHeaderRow = true
	d.table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	d.table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		if id.Col >= 0 {
			o.(*widget.Label).SetText(resultHeads[workspaceResultColumns[id.Col]])
		}
	}
	for i, w := range []float32{132, 76, 130, 74, 110, 112, 150, 230} {
		d.table.SetColumnWidth(i, w)
	}
	d.table.OnSelected = func(id widget.TableCellID) {
		if i, ok := resultIndexForVisibleRow(id.Row, d.visibleResultRows, len(d.snapshot.Results)); ok {
			d.table.selectRow(id.Row)
			d.selectedResultRow = i
			d.selectedResultAddress = d.snapshot.Results[i].Address
			d.updateControls()
		}
	}
	d.table.onDoubleClick = func(visibleRow int) {
		index, ok := resultIndexForVisibleRow(visibleRow, d.visibleResultRows, len(d.snapshot.Results))
		if !ok {
			return
		}
		d.selectedResultRow = index
		d.selectedResultAddress = d.snapshot.Results[index].Address
		d.updateControls()
		d.showPointControlDialog()
	}
	d.table.OnUnselected = func(widget.TableCellID) {
		d.table.clearSelectedRow()
		d.selectedResultRow = -1
		d.selectedResultAddress = device.Address{}
		d.updateControls()
	}
	d.emptyHint = widget.NewLabelWithStyle("连接 PLC，输入地址，点击读取。", fyne.TextAlignCenter, fyne.TextStyle{})
	d.allowWrite = widget.NewCheck("允许写入（操作前仍需确认）", func(bool) { d.updateControls() })
	d.writeValue = entry("", "目标值（数组用逗号分隔）")
	d.writeBtn = widget.NewButtonWithIcon("确认写入…", theme.UploadIcon(), d.confirmWrite)
	d.writeBtn.Importance = widget.WarningImportance
	submit(d.writeValue, d.writeBtn)
	d.writeAddress = entry("", "独立控制地址，留空使用读取地址")
	d.writeKind = widget.NewSelect(append([]string{"CHAR"}, d.kind.Options...), nil)
	d.writeKind.SetSelected("DINT")
	d.writeCount = entry("1", "数量")
	d.controlTarget = widget.NewLabel("控制地址：当前读取地址")
	d.controlTarget.Truncation = fyne.TextTruncateEllipsis
	d.useReadBtn = widget.NewButton("使用读取地址", d.useReadControl)
	d.boolTrueBtn = widget.NewButton("填 1", func() { d.writeValue.SetText("true") })
	d.boolFalseBtn = widget.NewButton("填 0", func() { d.writeValue.SetText("false") })
	d.writeValue.OnChanged = func(string) { d.updateControls() }
	controlChanged := func(string) {
		if d.settingControlFields {
			return
		}
		d.controlPoint = nil
		d.controlGeneration = 0
		d.allowWrite.SetChecked(false)
		d.writeValue.SetText("")
		d.updateControls()
	}
	d.writeAddress.OnChanged = controlChanged
	d.writeKind.OnChanged = controlChanged
	d.writeCount.OnChanged = controlChanged
	// Do not carry a previously entered value over to a different manual target.
	manualChanged := func(string) {
		if d.controlPoint == nil && strings.TrimSpace(d.writeAddress.Text) == "" {
			d.allowWrite.SetChecked(false)
			d.writeValue.SetText("")
		}
		d.updateControls()
	}
	d.addresses.OnChanged = manualChanged
	d.kind.OnChanged = manualChanged
	d.count.OnChanged = manualChanged
	d.writeStatus = widget.NewLabel("")
	d.writeStatus.Wrapping = fyne.TextWrapBreak
	writeLine := container.NewBorder(nil, nil, d.allowWrite, container.NewHBox(d.boolFalseBtn, d.boolTrueBtn, d.writeBtn), d.writeValue)
	d.writeStatusScroll = container.NewVScroll(d.writeStatus)
	d.writeStatusScroll.SetMinSize(fyne.NewSize(0, 44))
	addressLine := container.NewBorder(nil, nil, sectionTitle("控制地址"), container.NewHBox(widget.NewLabel("类型"), d.writeKind, widget.NewLabel("数量"), container.NewGridWrap(fyne.NewSize(64, 34), d.writeCount), d.useReadBtn), d.writeAddress)
	bottom := container.NewVBox(widget.NewSeparator(), addressLine, d.controlTarget, writeLine, d.writeStatusScroll)
	summary := container.NewBorder(nil, nil, nil, container.NewHBox(d.resultDetailBtn, d.useSelectedBtn), d.resultSummary)
	d.resultSearch.OnChanged=func(string){d.refreshResultFilter()}
	d.resultQuality.OnChanged=func(string){d.refreshResultFilter()}
	filter:=container.NewBorder(nil,nil,nil,container.NewHBox(d.resultQuality,d.resultFilterInfo),d.resultSearch)
	top := container.NewVBox(fields, actions, d.pollingTiming, d.tableInfo, summary,filter)
	return container.NewBorder(top, bottom, nil, nil, container.NewStack(d.table, container.NewCenter(d.emptyHint)))
}

// resultRows 把读数转成表格行，并按点表期望值核对；返回各行核对结论。
func (d *Desktop) resultRows(results []device.ReadResult) ([][]string, []string) {
	rows := make([][]string, 0, len(results))
	verdicts := make([]string, 0, len(results))
	for _, r := range results {
		addr := r.Address.Original
		if addr == "" {
			addr = r.Address.String()
		}
		m := d.meta[pointKey(addr)]
		value := "—"
		if r.Quality == "GOOD" {
			value = device.FormatValue(r.Value)
			if m.Unit != "" {
				value += " " + m.Unit
			}
		}
		verdict := pointtable.Check(r, m.Expected)
		verdicts = append(verdicts, verdict)
		if verdict == pointtable.Mismatch {
			verdict += "（期望 " + m.Expected + "）"
		}
		typ := string(r.Address.Type)
		if r.Address.Type == "STRING" {
			typ = fmt.Sprintf("STRING[%d]", r.Address.StringLength)
		}
		when := "—"
		if !r.Time.IsZero() {
			when = r.Time.Local().Format("15:04:05.000")
		}
		rows = append(rows, []string{addr, m.Name, typ, value, verdict, r.Quality, when, r.Error})
	}
	return rows, verdicts
}

// tableSummary 显示当前点表与最近一次读取的核对汇总。
func (d *Desktop) tableSummary(verdicts []string) (string, widget.Importance) {
	t := d.pointTable
	if t == nil {
		return "", widget.LowImportance
	}
	text := fmt.Sprintf("点表：%s", t.Name)
	if t.Sheet != "" {
		text += "（" + t.Sheet + "）"
	}
	text += fmt.Sprintf(" · %d 点", len(t.Points))
	if len(t.Skipped) > 0 {
		text += fmt.Sprintf(" · 跳过 %d 行", len(t.Skipped))
	}
	if d.snapshot.ReadTotal > 0 {
		state := "已逐点读取"
		if d.snapshot.ReadingEach {
			state = "逐点读取中"
		}
		text += fmt.Sprintf(" · %s %d/%d", state, d.snapshot.ReadCompleted, d.snapshot.ReadTotal)
	}
	if len(verdicts) == 0 {
		if d.snapshot.ReadingEach {
			return text, widget.WarningImportance
		}
		return text + " · 尚未读取", widget.MediumImportance
	}
	importance := widget.SuccessImportance
	if d.snapshot.ReadingEach {
		importance = widget.WarningImportance
	}
	for _, v := range verdicts {
		if v != "" && v != pointtable.Match {
			importance = widget.DangerImportance
		}
	}
	return text + " · " + pointtable.Tally(verdicts), importance
}

func (d *Desktop) confirmWrite() {
	if !d.allowWrite.Checked || d.writeBtn.Disabled() {
		return
	}
	p, err := d.effectiveControlPoint()
	if err != nil {
		dialog.ShowError(err, d.win)
		return
	}
	s := d.controller.Snapshot()
	if s.State != "connected" || s.Generation != d.snapshot.Generation ||
		(d.controlPoint != nil && s.Generation != d.controlGeneration) {
		dialog.ShowInformation("连接已变化", "请重新选择控制点位。", d.win)
		return
	}
	req := service.WriteRequest{Point: p, Value: d.writeValue.Text, Generation: s.Generation}
	preview, err := d.controller.PreviewWrite(req)
	if err != nil {
		dialog.ShowError(err, d.win)
		return
	}
	value := req.Value
	if value == "" {
		value = "（空字符串）"
	}
	d.confirmation = dialog.NewConfirm("确认 PLC 写入", fmt.Sprintf("目标：%s\n地址：%s\n实际地址：%s\n类型：%s × %d\n当前值：%s\n目标值：%s\n编码预览：%s\n\n确认后先读取原值，再写入并于 0 / 200 / 1000 ms 读回。分段写入非原子操作，UNKNOWN 不会自动重试。", s.Target, p.Address, preview.Address.String(), p.Type, p.Count, d.controlCurrentValue(preview.Address), value, controlHex(preview.Bytes)), func(ok bool) {
		if !ok {
			return
		}
		current, err := d.effectiveControlPoint()
		if err != nil || current != req.Point || d.writeValue.Text != req.Value || d.controller.Snapshot().Generation != req.Generation || !d.allowWrite.Checked || d.busy != 0 {
			dialog.ShowInformation("控制参数已变化", "请重新确认当前控制指令。", d.win)
			return
		}
		d.run(func(ctx context.Context) error { return d.controller.VerifyWrite(ctx, req, true) })
	}, d.win)
	d.confirmation.SetConfirmText("确认写入")
	d.confirmation.SetDismissText("取消")
	d.confirmation.Show()
}
