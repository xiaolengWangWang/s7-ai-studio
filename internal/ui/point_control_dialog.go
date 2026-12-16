package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
)

type pointControlDialog struct {
	dialog       *dialog.CustomDialog
	confirmation *dialog.ConfirmDialog
	point        service.Point
	result       device.ReadResult
	generation   uint64
	selectedRow  int
	pointName    string
	current      *widget.Label
	quality      *widget.Label
	sampledAt    *widget.Label
	target       *widget.Entry
	allow        *widget.Check
	reason       *widget.Label
	status       *widget.Label
	writeBtn     *widget.Button
	trueBtn      *widget.Button
	falseBtn     *widget.Button
}

func pointFromReadResult(result device.ReadResult) service.Point {
	address := result.Address.Original
	if address == "" {
		address = result.Address.String()
	}
	kind := result.Address.Type
	if kind == "STRING" {
		kind = device.DataType(fmt.Sprintf("STRING[%d]", result.Address.StringLength))
	}
	return service.Point{Address: address, Type: kind, Count: result.Address.Count}
}

func sameResolvedAddress(a, b device.Address) bool {
	a.Original = ""
	b.Original = ""
	return a == b
}

func findPointResult(results []device.ReadResult, address device.Address) (device.ReadResult, bool) {
	for _, result := range results {
		if sameResolvedAddress(result.Address, address) {
			return result, true
		}
	}
	return device.ReadResult{}, false
}

func pointControlEligibilityReason(snapshot service.Snapshot, generation uint64, busy int, selectionMatches bool, current device.ReadResult, found bool) string {
	if snapshot.State != "connected" {
		return "PLC 当前未连接，禁止写入"
	}
	if snapshot.Reconnecting {
		return "PLC 正在重连，禁止写入"
	}
	if snapshot.Generation != generation {
		return "连接代次已变化，请重新选择点位"
	}
	if busy > 0 || snapshot.Polling || snapshot.ReadingEach {
		return "通讯任务正在执行，请先停止任务"
	}
	if !selectionMatches {
		return "当前选中点位已变化，请重新打开控制窗口"
	}
	if !found || current.Quality != "GOOD" {
		return "点位质量不是 GOOD，禁止写入"
	}
	return ""
}

func (d *Desktop) showPointControlDialog() {
	if d.pointControlDialog != nil {
		d.pointControlDialog.dialog.Show()
		return
	}
	result, ok := d.selectedResult()
	if !ok {
		return
	}
	snapshot := d.controller.Snapshot()
	if snapshot.Generation != d.snapshot.Generation {
		return
	}

	point := pointFromReadResult(result)
	pointName := point.Address
	if d.selectedResultRow >= 0 && d.selectedResultRow < len(d.rows) && d.rows[d.selectedResultRow][1] != "" {
		pointName = d.rows[d.selectedResultRow][1]
	}
	if meta, exists := d.meta[pointKey(point.Address)]; exists && meta.Name != "" {
		pointName = meta.Name
	}

	pc := &pointControlDialog{
		point:       point,
		result:      result,
		generation:  snapshot.Generation,
		selectedRow: d.selectedResultRow,
		pointName:   pointName,
	}
	pc.current = widget.NewLabel("—")
	pc.quality = widget.NewLabel(result.Quality)
	pc.sampledAt = widget.NewLabel(formatPointSampleTime(result.Time))
	pc.target = entry("", "输入目标值")
	pc.allow = widget.NewCheck("允许写入（默认关闭，确认前仍会再次校验）", func(bool) {
		d.refreshPointControlDialog()
	})
	pc.reason = widget.NewLabel("")
	pc.reason.Wrapping = fyne.TextWrapWord
	pc.status = widget.NewLabel("尚未执行控制")
	pc.status.Wrapping = fyne.TextWrapWord
	pc.writeBtn = widget.NewButtonWithIcon("确认写入…", theme.UploadIcon(), func() {
		d.confirmPointWrite(pc)
	})
	pc.writeBtn.Importance = widget.WarningImportance
	pc.writeBtn.Disable()
	pc.trueBtn = widget.NewButton("填入 true", func() { pc.target.SetText("true") })
	pc.falseBtn = widget.NewButton("填入 false", func() { pc.target.SetText("false") })
	pc.trueBtn.Hide()
	pc.falseBtn.Hide()
	if point.Type == "BOOL" && point.Count == 1 {
		pc.trueBtn.Show()
		pc.falseBtn.Show()
	}
	pc.target.OnChanged = func(string) {
		d.refreshPointControlDialog()
	}

	closeBtn := widget.NewButton("关闭", func() {
		pc.dialog.Hide()
		if d.pointControlDialog == pc {
			d.pointControlDialog = nil
		}
	})
	info := container.NewGridWithColumns(2,
		container.NewVBox(sectionTitle("点位名称"), widget.NewLabel(pointName)),
		container.NewVBox(sectionTitle("控制地址"), widget.NewLabel(point.Address)),
		container.NewVBox(sectionTitle("数据类型"), widget.NewLabel(fmt.Sprintf("%s × %d", point.Type, point.Count))),
		container.NewVBox(sectionTitle("质量"), pc.quality),
		container.NewVBox(sectionTitle("最近读取值"), pc.current),
		container.NewVBox(sectionTitle("采集时间"), pc.sampledAt),
	)
	actions := container.NewHBox(pc.trueBtn, pc.falseBtn)
	footer := container.NewHBox(pc.writeBtn, closeBtn)
	content := container.NewVBox(
		info,
		widget.NewSeparator(),
		sectionTitle("目标值"),
		pc.target,
		actions,
		pc.allow,
		pc.reason,
		pc.status,
	)
	panel := container.NewBorder(nil, footer, nil, nil, container.NewScroll(content))
	pc.dialog = dialog.NewCustomWithoutButtons("点位控制", panel, d.win)
	pc.dialog.Resize(settingsDialogSize(d.win.Canvas().Size(), 620, 520))
	d.pointControlDialog = pc
	d.refreshPointControlDialog()
	pc.dialog.Show()
}

func formatPointSampleTime(value time.Time) string {
	if value.IsZero() {
		return "—"
	}
	return value.Local().Format("2006-01-02 15:04:05.000")
}

func (d *Desktop) refreshPointControlDialog() {
	if d.pointControlDialog != nil {
		d.pointControlDialog.refresh(d)
	}
}

func (pc *pointControlDialog) refresh(d *Desktop) {
	if pc == nil {
		return
	}
	snapshot := d.controller.Snapshot()
	current, found := findPointResult(snapshot.Results, pc.result.Address)
	selectionMatches := d.selectedResultRow == pc.selectedRow && d.selectedResultAddress == pc.result.Address
	reason := pointControlEligibilityReason(snapshot, pc.generation, d.busy, selectionMatches, current, found)

	if found {
		pc.quality.SetText(current.Quality)
		pc.sampledAt.SetText(formatPointSampleTime(current.Time))
		if current.Quality == "GOOD" {
			value := device.FormatValue(current.Value)
			if meta, ok := d.meta[pointKey(pc.point.Address)]; ok && meta.Unit != "" {
				value += " " + meta.Unit
			}
			pc.current.SetText(value + "（最近读取，非实时保证）")
		} else {
			pc.current.SetText("当前读数不可用")
		}
	} else {
		pc.current.SetText("未取得当前读数")
	}

	if reason == "" && !pc.allow.Checked {
		reason = "当前为只读模式，勾选允许写入后才能继续"
	}
	if reason == "" {
		value := pc.target.Text
		isString := strings.HasPrefix(string(pc.point.Type), "STRING[") && pc.point.Count == 1
		if value == "" && !isString {
			reason = "请输入目标值"
		} else {
			_, err := d.controller.PreviewWrite(service.WriteRequest{
				Point: pc.point, Value: value, Generation: pc.generation,
			})
			if err != nil {
				reason = err.Error()
			}
		}
	}
	pc.reason.SetText(reason)
	if reason == "" && pc.allow.Checked {
		pc.writeBtn.Enable()
	} else {
		pc.writeBtn.Disable()
	}
}

func (d *Desktop) pointControlPreview(pc *pointControlDialog, req service.WriteRequest) (device.ReadResult, service.WritePreview, error) {
	if pc == nil || req.Point != pc.point || req.Generation != pc.generation || req.Value != pc.target.Text || !pc.allow.Checked {
		return device.ReadResult{}, service.WritePreview{}, fmt.Errorf("控制参数已变化，请重新确认")
	}
	snapshot := d.controller.Snapshot()
	current, found := findPointResult(snapshot.Results, pc.result.Address)
	selectionMatches := d.selectedResultRow == pc.selectedRow && d.selectedResultAddress == pc.result.Address
	if reason := pointControlEligibilityReason(snapshot, pc.generation, d.busy, selectionMatches, current, found); reason != "" {
		return device.ReadResult{}, service.WritePreview{}, fmt.Errorf("%s", reason)
	}
	isString := strings.HasPrefix(string(pc.point.Type), "STRING[") && pc.point.Count == 1
	if req.Value == "" && !isString {
		return device.ReadResult{}, service.WritePreview{}, fmt.Errorf("请输入目标值")
	}
	preview, err := d.controller.PreviewWrite(req)
	if err != nil {
		return device.ReadResult{}, service.WritePreview{}, err
	}
	return current, preview, nil
}

func (d *Desktop) confirmPointWrite(pc *pointControlDialog) {
	if pc == nil || !pc.allow.Checked {
		return
	}
	req := service.WriteRequest{Point: pc.point, Value: pc.target.Text, Generation: pc.generation}
	current, preview, err := d.pointControlPreview(pc, req)
	if err != nil {
		pc.status.SetText("无法确认写入条件：" + err.Error())
		d.refreshPointControlDialog()
		return
	}
	currentValue := device.FormatValue(current.Value)
	if meta, ok := d.meta[pointKey(pc.point.Address)]; ok && meta.Unit != "" {
		currentValue += " " + meta.Unit
	}
	message := fmt.Sprintf(
		"设备：%s\n点位：%s\n地址：%s\n实际协议地址：%s\n类型：%s × %d\n当前值：%s（最近读取，非实时保证）\n目标值：%s\n编码预览：%s\n\n确认后先读取原值，再执行一次写入，并于 0 / 200 / 1000 ms 读回验证。UNKNOWN 不会自动重试。",
		d.snapshot.Target, pc.pointName, pc.point.Address, preview.Address.String(),
		pc.point.Type, pc.point.Count, currentValue, req.Value, controlHex(preview.Bytes),
	)
	pc.confirmation = newWriteConfirmation(message, func(approved bool) {
		if !approved {
			return
		}
		_, latestPreview, err := d.pointControlPreview(pc, req)
		if err != nil {
			pc.status.SetText("控制条件已变化，未发送写入：" + err.Error())
			d.refreshPointControlDialog()
			return
		}
		if latestPreview.Address != preview.Address || controlHex(latestPreview.Bytes) != controlHex(preview.Bytes) {
			pc.status.SetText("实际地址或编码已变化，请重新确认")
			return
		}
		pc.status.SetText("正在执行一次写入与读回验证…")
		d.runWithCompletion(func(ctx context.Context) error {
			return d.controller.VerifyWrite(ctx, req, true)
		}, func(err error) {
			snapshot := d.controller.Snapshot()
			if err != nil {
				pc.status.SetText("执行结果：" + err.Error())
			} else if snapshot.ControlVerification != nil {
				pc.status.SetText(verificationText(snapshot.ControlVerification))
			} else {
				pc.status.SetText("写入已结束，但没有取得读回验证结果")
			}
		})
	}, d.win)
	pc.confirmation.Show()
}

// Keep the decision buttons outside the scrollable preview, including for long
// PLC addresses and array values. The caller still revalidates the write.
func newWriteConfirmation(message string, callback func(bool), parent fyne.Window) *dialog.ConfirmDialog {
	preview := widget.NewLabel(message)
	preview.Wrapping = fyne.TextWrapBreak
	preview.Selectable = true
	confirm := dialog.NewCustomConfirm("确认 PLC 写入", "确认写入", "取消",
		container.NewVScroll(preview), callback, parent)
	confirm.Resize(settingsDialogSize(parent.Canvas().Size(), 620, 470))
	return confirm
}
