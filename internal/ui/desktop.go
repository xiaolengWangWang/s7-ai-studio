// Package ui contains the Chinese single-workspace desktop.
package ui

import (
	"image"
	"context"
	"errors"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"log"
	"os"
	"s7-ai-studio/assets/icon"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/pointtable"
	"s7-ai-studio/internal/service"
	"s7-ai-studio/platform"
	"sync"
	"time"
)

type Desktop struct {
	resultSearch *widget.Entry
	resultQuality *widget.Select
	resultFilterInfo *widget.Label
	visibleResultRows []int
	favoritePoints map[string]bool
	favoriteKey string
	trends *trendBuffer
	trendDialogOpen bool
	trendRefresh func()

	parent *Desktop
	version string
	childrenMu sync.Mutex
	children map[*Desktop]struct{}
	childrenClosed bool
	writeAddress, writeCount *widget.Entry
	writeKind *widget.Select
	settingControlFields bool
	selectedResultRow int
	selectedResultAddress device.Address
	controlPoint *service.Point
	controlGeneration uint64
	controlTarget *widget.Label
	resultDetailBtn, useSelectedBtn, useReadBtn, boolTrueBtn, boolFalseBtn *widget.Button
	writeStatusScroll *container.Scroll
	menu *workspaceMenu
	showAdvanced func()
	configCheckBtn *widget.Button
	appearance *appearanceControls
	resultSummary *widget.Label
	operationMode *widget.Label
	app                                                                                                      fyne.App
	win                                                                                                      fyne.Window
	controller                                                                                               *service.Controller
	ctx                                                                                                      context.Context
	cancel                                                                                                   context.CancelFunc
	workerMu                                                                                                 sync.Mutex
	workers, refreshWorkers                                                                                  sync.WaitGroup
	stopped                                                                                                  bool
	once, showOnce                                                                                           sync.Once
	shutdownErr                                                                                              error
	busy                                                                                                     int
	revision, generation                                                                                     uint64
	snapshot                                                                                                 service.Snapshot
	heading, status, lastError, recordStatus, writeStatus, emptyHint, packetCount                            *widget.Label
	activity                                                                                                 *widget.Activity
	family                                                                                                   *widget.Select
	readMode                                                                                                 *widget.Select
	target, rack, slot, localTSAP, remoteTSAP, timeout, vdb, voffset, addresses, count, interval, writeValue *widget.Entry
	kind                                                                                                     *widget.Select
	connectBtn, disconnectBtn, demoBtn, stopDemoBtn, readBtn, pollBtn, stopPollBtn, writeBtn                 *widget.Button
	diagnosticsBtn                                                                                           *widget.Button
	connectionDetails                                                                                        *widget.Label
	copyPacketBtn, openRecordBtn, importBtn, clearTableBtn, copyResultBtn                                    *widget.Button
	connectionError                                                                                          *fyne.Container
	tabs                                                                                                     *container.AppTabs
	packetTab, logTab                                                                                        *container.TabItem
	tableInfo                                                                                                *widget.Label
	pollingTiming                                                                                            *widget.Label
	pointTable                                                                                               *pointtable.Table
	meta                                                                                                     map[string]pointtable.Point
	allowWrite                                                                                               *widget.Check
	confirmation                                                                                             *dialog.ConfirmDialog
	pointControlDialog                                                                                         *pointControlDialog
	table                                                                                                    *resultTable
	rows                                                                                                     [][]string
	packets                                                                                                  *widget.List
	packetSelection                                                                                          int
	packetFilter                                                                                             string
	packetFilterSelect                                                                                       *widget.Select
	shownPackets                                                                                             []device.Event
	wire, wireHint                                                                                           *widget.Label
	logs                                                                                                     *logView
	updates                                                                                                  *updateView
}

func NewDesktop(a fyne.App, c *service.Controller, version string) *Desktop {
	return newDesktop(a,c,version,nil)
}

func newDesktop(a fyne.App, c *service.Controller, version string, parent *Desktop) *Desktop {
	ctx, cancel := context.WithCancel(context.Background())
	d := &Desktop{app: a, controller: c, ctx: ctx, cancel: cancel, packetSelection: -1, selectedResultRow: -1, parent:parent, version:version, children:make(map[*Desktop]struct{})}
	d.appearance = newAppearanceControls(a)
	title := "S7 AI Studio " + version
	if parent != nil { title += " · 独立设备" }
	d.win = a.NewWindow(title)
	d.win.SetIcon(icon.Application())
	d.heading = widget.NewLabelWithStyle("S7 AI Studio  "+version+" · 正式版", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	d.status = widget.NewLabelWithStyle("未连接", fyne.TextAlignTrailing, fyne.TextStyle{Bold: true})
	d.status.Truncation = fyne.TextTruncateEllipsis
	d.activity = widget.NewActivity()
	d.activity.Hide()
	d.lastError = widget.NewLabel("")
	d.lastError.Importance = widget.DangerImportance
	d.lastError.Wrapping = fyne.TextWrapWord
	d.lastError.Selectable = true
	d.lastError.Hide()
	viewLogs := widget.NewButtonWithIcon("查看日志", theme.DocumentIcon(), func() { d.tabs.Select(d.logTab) })
	d.connectionError = container.NewBorder(nil, nil, nil, viewLogs, d.lastError)
	d.connectionError.Hide()
	d.recordStatus = widget.NewLabel("")
	d.recordStatus.Truncation = fyne.TextTruncateEllipsis
	d.recordStatus.Selectable = true
	d.openRecordBtn = widget.NewButtonWithIcon("打开记录目录", theme.FolderOpenIcon(), d.openRecords)
	d.operationMode = widget.NewLabel("只读模式")
	d.operationMode.Importance = widget.SuccessImportance
	header := container.NewBorder(nil, nil, d.operationMode, d.activity, d.status)
	top := container.NewVBox(header, widget.NewSeparator(), d.connectionPanel(), d.connectionError)
	d.updates = newUpdateView(d, version)
	d.logs = newLogView(d)
	d.packetTab = container.NewTabItemWithIcon("报文", theme.StorageIcon(), d.packetPanel())
	d.logTab = container.NewTabItemWithIcon("日志", theme.DocumentIcon(), d.logs.panel())
	d.tabs = container.NewAppTabs(
		container.NewTabItemWithIcon("点位与读写", theme.ListIcon(), d.pointsPanel()),
		d.packetTab,
		d.logTab)
	d.menu = newWorkspaceMenu(d)
	// Preserve the minimum usable width of the PLC controls on scaled displays.
	body := container.NewScroll(container.NewBorder(top, nil, nil, nil, d.tabs))
	footer := container.NewBorder(widget.NewSeparator(), nil, nil, nil, d.recordStatus)
	d.win.SetContent(container.NewPadded(container.NewBorder(nil, footer, nil, nil, body)))
	d.win.SetMainMenu(d.menu.main)
	w, h := platform.WorkArea()
	d.win.Resize(platform.FitSize(fyne.NewSize(1180, 820), w, h, d.win.Canvas().Scale()))
	if parent == nil { d.loadInputs() }
	d.refresh(c.Snapshot())
	d.win.SetCloseIntercept(func() {
		d.cancel()
		go func() {
			if e := d.Shutdown(); e != nil {
				log.Printf("保存记录/退出失败: %v", e)
			}
			fyne.Do(func() {
				d.win.SetCloseIntercept(nil)
				d.win.Close()
				if d.parent == nil {
					a.Quit()
				} else {
					d.parent.removeDeviceWorkspace(d)
				}
			})
		}()
	})
	return d
}
func (d *Desktop) Window() fyne.Window { return d.win }

// CaptureVerifiedDemo must be called on the Fyne UI thread. Wait for the
// asynchronous refresh to apply the confirmed demo result.
func (d *Desktop) CaptureVerifiedDemo() image.Image {
	s := d.controller.Snapshot()
	if d.snapshot.Revision != s.Revision || s.DemoTarget == "" || s.Target != s.DemoTarget ||
		s.WriteResult == nil || s.WriteResult.State != "CONFIRMED" || s.Readback != "一致" || len(d.rows) == 0 {
		return nil
	}
	return d.win.Canvas().Capture()
}
func (d *Desktop) Show() {
	d.showOnce.Do(func() {
		d.refreshWorkers.Add(1)
		go func() {
			defer d.refreshWorkers.Done()
			tick := time.NewTicker(250 * time.Millisecond)
			defer tick.Stop()
			var lastRevision uint64
			for {
				select {
				case <-d.ctx.Done():
					return
				case <-tick.C:
					s := d.controller.Snapshot()
					if s.Revision == lastRevision {
						continue
					}
					lastRevision = s.Revision
					fyne.Do(func() {
						if d.ctx.Err() == nil {
							d.refresh(s)
						}
					})
				}
			}
		}()
	})
	d.win.Show()
}
func (d *Desktop) Shutdown() error {
	d.once.Do(func() {
		d.workerMu.Lock()
		d.stopped = true
		d.cancel()
		d.workerMu.Unlock()
		d.shutdownErr = errors.Join(d.closeDeviceWorkspaces(), d.controller.Close())
		d.workers.Wait()
		d.refreshWorkers.Wait()
	})
	return d.shutdownErr
}
func (d *Desktop) run(fn func(context.Context) error) {
	d.runWithCompletion(fn, nil)
}

func (d *Desktop) runWithCompletion(fn func(context.Context) error, done func(error)) {
	d.workerMu.Lock()
	if d.stopped {
		d.workerMu.Unlock()
		return
	}
	d.workers.Add(1)
	d.workerMu.Unlock()
	d.busy++
	d.updateControls()
	go func() {
		defer d.workers.Done()
		err := fn(d.ctx)
		fyne.Do(func() {
			if d.ctx.Err() != nil {
				return
			}
			d.busy--
			d.refresh(d.controller.Snapshot())
			d.updateControls()
			if done != nil {
				done(err)
			} else if err != nil {
				dialog.ShowError(err, d.win)
			}
		})
	}()
}
func (d *Desktop) openRecords() {
	dir := d.snapshot.RecordDir
	if info, e := os.Stat(dir); e != nil || !info.IsDir() {
		dialog.ShowError(errors.New("记录目录不可用："+dir), d.win)
		return
	}
	if e := platform.OpenFile(dir); e != nil {
		dialog.ShowError(e, d.win)
	}
}
func enable(w *widget.Button, yes bool) {
	if yes {
		w.Enable()
	} else {
		w.Disable()
	}
}
func visible(o fyne.CanvasObject, yes bool) {
	if yes {
		o.Show()
	} else {
		o.Hide()
	}
}

// setText 只在内容变化时更新，避免每 250 ms 刷新打断用户选中文本。
func setText(l *widget.Label, text string, importance widget.Importance) {
	if l.Text != text || l.Importance != importance {
		l.Importance = importance
		l.SetText(text)
	}
}
func (d *Desktop) updateControls() {
	s := d.snapshot
	ready := s.State == "connected"
	idle := d.busy == 0 && !d.updates.restarting
	enable(d.connectBtn, idle && !s.Reconnecting)
	enable(d.disconnectBtn, s.State == "connecting" || ready || s.State == "error" || s.Reconnecting)
	enable(d.diagnosticsBtn, ready && idle)
	visible(d.demoBtn, s.DemoTarget == "")
	enable(d.demoBtn, idle && s.DemoTarget == "")
	visible(d.stopDemoBtn, s.DemoTarget != "")
	enable(d.readBtn, ready && idle)
	visible(d.pollBtn, !s.Polling && !s.Reconnecting)
	enable(d.pollBtn, ready && idle && !s.Polling && !s.Reconnecting)
	visible(d.stopPollBtn, s.Polling || s.Reconnecting)
	d.refreshControlActions(ready, idle)
	if d.allowWrite.Checked {
		setText(d.operationMode, "写入已启用 · 仍需确认", widget.WarningImportance)
	} else {
		setText(d.operationMode, "只读模式", widget.SuccessImportance)
	}
	enable(d.importBtn, idle)
	enable(d.clearTableBtn, idle && d.pointTable != nil)
	enable(d.copyResultBtn, len(d.rows) > 0)
	enable(d.copyPacketBtn, d.wire.Text != "")
	d.updates.refresh()
	if d.menu != nil {
		d.menu.refresh(d)
	}
	d.refreshPointControlDialog()
	visible(d.activity, !idle || s.State == "connecting")
	if d.activity.Visible() {
		d.activity.Start()
	} else {
		d.activity.Stop()
	}
}

var stateText = map[string]string{"disconnected": "未连接", "connecting": "连接中…", "connected": "已连接", "error": "通讯失败，需重新连接", "closed": "已关闭"}
var stateImportance = map[string]widget.Importance{"connecting": widget.WarningImportance, "connected": widget.SuccessImportance, "error": widget.DangerImportance}

func writeImportance(state, readback string) widget.Importance {
	switch {
	case state == "CONFIRMED" && readback == "一致":
		return widget.SuccessImportance
	case state == "REJECTED":
		return widget.DangerImportance
	}
	return widget.WarningImportance
}
func (d *Desktop) refresh(s service.Snapshot) {
	if s.Revision < d.revision {
		return
	}
	d.revision = s.Revision
	if d.generation != s.Generation {
		d.generation = s.Generation
		d.favoriteKey = favoriteStorageKey(s.Target,d.family.Selected)
		d.favoritePoints = loadFavoritePoints(d.app.Preferences(),d.favoriteKey)
		d.trends = nil
		d.controlPoint = nil
		d.controlGeneration = 0
		d.setControlFields("", "DINT", 1)
		d.selectedResultRow = -1
		d.selectedResultAddress = device.Address{}
		d.table.UnselectAll()
		d.writeValue.SetText("")
		d.allowWrite.SetChecked(false)
		if s.DemoTarget != "" && s.Target == s.DemoTarget {
			d.target.SetText(s.Target)
			d.family.SetSelected("s7-300")
			if d.pointTable == nil { // 已导入的点表保留，便于直接对演示对端读取
				d.addresses.SetText("DB1.DBD0")
				d.kind.SetSelected("DINT")
				d.count.SetText("1")
			}
		}
	}
	d.snapshot = s
	text := "● " + stateText[s.State]
	if s.Target != "" {
		text += "  " + s.Target
	}
	if s.DemoTarget != "" {
		text += "  · 本机演示（合成协议对端）"
	}
	if s.Reconnecting {
		text += "  · 自动重连中"
	} else if s.Polling {
		text += "  · 轮询中"
	}
	setText(d.status, text, stateImportance[s.State])
	setText(d.lastError, s.LastError, widget.DangerImportance)
	visible(d.lastError, s.LastError != "")
	visible(d.connectionError, s.LastError != "")
	d.refreshConnectionDetails(s)
	rows, verdicts := d.resultRows(s.Results)
	d.rows = rows
	if d.selectedResultRow >= len(s.Results) || (d.selectedResultRow >= 0 && s.Results[d.selectedResultRow].Address != d.selectedResultAddress) {
		d.selectedResultRow = -1
		d.selectedResultAddress = device.Address{}
		d.table.UnselectAll()
	}
	d.refreshResultFilter()
	d.captureTrend(s)
	setText(d.resultSummary, resultQualitySummary(s.Results), resultQualityImportance(s.Results))
	info, infoImportance := d.tableSummary(verdicts)
	setText(d.tableInfo, info, infoImportance)
	visible(d.tableInfo, info != "")
	setText(d.pollingTiming, pollingTimingText(s), widget.MediumImportance)
	visible(d.pollingTiming, s.Polling || s.PollingTiming.Samples > 0)
	visible(d.emptyHint, len(d.rows) == 0)
	writeText, importance := "写入前请核对地址与目标值。", widget.MediumImportance
	if r := s.WriteResult; r != nil {
		writeText, importance = "写入 "+r.State+" · 读回"+s.Readback, writeImportance(r.State, s.Readback)
		if r.Error != "" {
			writeText += "\n" + r.Error
		}
		for _, part := range r.Segments {
			writeText += "\n" + part.Address.String() + "  " + part.State
			if part.Error != "" {
				writeText += "  " + part.Error
			}
		}
	}
	if report := s.ControlVerification; report != nil {
		writeText += "\n" + verificationText(report)
		switch report.State {
		case service.VerificationPass:
			importance = widget.SuccessImportance
		case service.VerificationPending, service.VerificationUnknown:
			importance = widget.WarningImportance
		default:
			importance = widget.DangerImportance
		}
	}
	setText(d.writeStatus, writeText, importance)
	d.refreshPackets()
	d.logs.refresh(s.Logs)
	record, importance := "记录正常 · 按天及 50 MB 轮转 · "+s.RecordDir, widget.MediumImportance
	if s.RecordError != "" {
		record, importance = "记录失败："+s.RecordError, widget.DangerImportance
	}
	setText(d.recordStatus, record, importance)
	d.updateControls()
}
