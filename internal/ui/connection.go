package ui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/profile"
	"s7-ai-studio/internal/service"
	"strconv"
	"strings"
	"time"
)

func entry(text, placeholder string) *widget.Entry {
	e := widget.NewEntry()
	e.SetText(text)
	e.SetPlaceHolder(placeholder)
	return e
}

// submit 让回车与点击按钮等效；按钮不可用时忽略。
func submit(e *widget.Entry, b *widget.Button) {
	e.OnSubmitted = func(string) {
		if !b.Disabled() && b.Visible() {
			b.OnTapped()
		}
	}
}
func (d *Desktop) connectionPanel() fyne.CanvasObject {
	d.family = widget.NewSelect([]string{"s7-300", "s7-1200", "s7-1200-g2", "s7-1500", "s7-200", "s7-200-cn", "s7-200-smart", "s7-200-smart-g2", "s7-400", "et-200sp", "et-200pro", "et-200s", "et-200x", "software-controller", "open-controller", "drive-controller", "winac", "siplus", "logo", "generic-s7-tcp"}, nil)
	d.family.SetSelected("s7-300")
	d.target = entry("", "IP / 主机名[:端口]，默认 102")
	readConfig := func() (service.Config, bool) {
		p, _ := profile.Lookup(d.family.Selected)
		if p.NeedsTSAP && strings.TrimSpace(d.remoteTSAP.Text) == "" {
			d.showAdvanced()
			d.win.Canvas().Focus(d.remoteTSAP)
			return service.Config{}, false
		}
		cfg, err := d.config()
		if err != nil {
			dialog.ShowError(err, d.win)
		}
		return cfg, err == nil
	}
	d.connectBtn = widget.NewButtonWithIcon("连接", theme.LoginIcon(), func() {
		cfg, ok := readConfig()
		if !ok {
			return
		}
		if _, err := cfg.CheckConnectionConfig(); err != nil {
			dialog.ShowError(err, d.win)
			return
		}
		d.target.SetText(cfg.Target)
		values := d.inputValues()
		d.run(func(ctx context.Context) error {
			e := d.controller.Connect(ctx, cfg)
			if e == nil {
				d.saveInputs(values)
			}
			return e
		})
	})
	d.connectBtn.Importance = widget.HighImportance
	submit(d.target, d.connectBtn)
	d.disconnectBtn = widget.NewButtonWithIcon("断开", theme.LogoutIcon(), func() { d.run(func(context.Context) error { return d.controller.Disconnect() }) })
	d.demoBtn = widget.NewButtonWithIcon("启动本机演示", theme.MediaPlayIcon(), func() { d.run(d.controller.StartDemo) })
	d.stopDemoBtn = widget.NewButtonWithIcon("停止演示", theme.MediaStopIcon(), func() { d.run(func(context.Context) error { return d.controller.StopDemo() }) })
	actions := container.NewHBox(d.connectBtn, d.disconnectBtn)
	line := container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel("PLC 系列"), d.family), actions, d.target)
	d.rack = entry("-1", "自动 -1")
	d.slot = entry("-1", "自动 -1")
	d.localTSAP = entry("", "默认 0x0100")
	d.remoteTSAP = entry("", "按现场配置")
	d.timeout = entry("2000", "毫秒")
	d.vdb = entry("0", "0 = 未映射")
	d.voffset = entry("0", "字节偏移")
	form := widget.NewForm(widget.NewFormItem("Local / Remote TSAP", container.NewGridWithColumns(2, d.localTSAP, d.remoteTSAP)), widget.NewFormItem("超时（ms）", d.timeout), widget.NewFormItem("V 映射 DB / 偏移", container.NewGridWithColumns(2, d.vdb, d.voffset)))
	tsapHint := widget.NewLabel("")
	tsapHint.Wrapping = fyne.TextWrapWord
	tsapHint.Hide()
	advancedContent := container.NewVScroll(container.NewVBox(tsapHint, form,
		widget.NewLabel("参数用于下一次连接，不会自动重连或写入 PLC。")))
	d.showAdvanced = func() {
		popup := dialog.NewCustom("高级连接配置", "完成", advancedContent, d.win)
		popup.Resize(settingsDialogSize(d.win.Canvas().Size(), 640, 420))
		popup.Show()
	}
	d.family.OnChanged = func(family string) {
		p, _ := profile.Lookup(family)
		d.localTSAP.SetPlaceHolder("默认 0x0100")
		d.remoteTSAP.SetPlaceHolder("按现场配置")
		d.vdb.SetPlaceHolder("0 = 未映射")
		visible(tsapHint, p.NeedsTSAP || p.DirectTSAP != nil)
		switch {
		case p.DirectTSAP != nil:
			d.localTSAP.SetPlaceHolder(fmt.Sprintf("默认 0x%04X", p.DirectTSAP.Local))
			d.remoteTSAP.SetPlaceHolder(fmt.Sprintf("默认 0x%04X", p.DirectTSAP.Remote))
			d.vdb.SetPlaceHolder("留 0 时按直连配置")
			tsapHint.SetText(fmt.Sprintf("SMART 直连默认 TSAP 0x%04X → 0x%04X，V 区映射到 DB1（同字节偏移）。网关或自定义 TSAP 下请填写实际 V 映射。", p.DirectTSAP.Local, p.DirectTSAP.Remote))
		case p.NeedsTSAP:
			tsapHint.SetText("右侧 Remote TSAP 必填。使用 PLC、模块或网关配置的实际值，支持 10.02 或 0x1002。")
			if family == "s7-200" || family == "s7-200-cn" {
				tsapHint.SetText(tsapHint.Text + " 如果现场是 S7-200 SMART，请选择 s7-200-smart。")
			}
		}
	}
	d.configCheckBtn = widget.NewButton("检查配置", func() {
		cfg, ok := readConfig()
		if !ok {
			return
		}
		info, err := cfg.CheckConnectionConfig()
		if err != nil {
			dialog.ShowError(err, d.win)
			return
		}
		text := fmt.Sprintf("目标 %s · %s\nLocal TSAP 0x%04X → Remote TSAP 0x%04X", cfg.Target, cfg.Family, info.LocalTSAP, info.RemoteTSAP)
		if info.RackSlotKnown {
			text += fmt.Sprintf("\n路由机架 %d / 槽 %d", info.Rack, info.Slot)
		}
		if info.VMapping.DB != 0 {
			text += fmt.Sprintf("\nV 区映射：DB%d，基址偏移 %d 字节", info.VMapping.DB, info.VMapping.BaseOffset)
		} else {
			switch cfg.Family {
			case "s7-200", "s7-200-cn", "s7-200-smart", "s7-200-smart-g2", "logo":
				text += "\nV 区未配置映射。"
			}
		}
		if strings.TrimSpace(d.addresses.Text) != "" {
			text += "\n\n" + d.pointAddressPreview(cfg)
		}
		detail := widget.NewLabel(text)
		detail.Selectable, detail.Wrapping = true, fyne.TextWrapWord
		view := container.NewVScroll(detail)
		view.SetMinSize(fyne.NewSize(420, 200))
		dialog.ShowCustom("配置检查 · 未发起连接", "关闭", view, d.win)
	})
	d.diagnosticsBtn = widget.NewButtonWithIcon("查询设备连接数", theme.ViewRefreshIcon(), func() {
		d.run(func(ctx context.Context) error {
			err := d.controller.RefreshConnectionStats(ctx)
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		})
	})
	d.connectionDetails = widget.NewLabel("")
	d.connectionDetails.Wrapping = fyne.TextWrapWord
	d.connectionDetails.Selectable = true
	rackSlot := container.NewHBox(widget.NewLabel("Rack"), container.NewGridWrap(fyne.NewSize(64, 34), d.rack),
		widget.NewLabel("Slot"), container.NewGridWrap(fyne.NewSize(64, 34), d.slot))
	details := container.NewBorder(nil, nil, rackSlot, nil, d.connectionDetails)
	return container.NewVBox(line, details)
}

func (d *Desktop) pointAddressPreview(cfg service.Config) string {
	points, err := d.points()
	if err != nil {
		return "点位检查失败：" + err.Error()
	}
	addresses, err := cfg.CheckPointAddresses(points)
	if err != nil {
		return "点位检查失败：" + err.Error()
	}
	const maxPreview = 6
	var text strings.Builder
	fmt.Fprintf(&text, "点位检查通过 · %d 个点", len(addresses))
	for _, address := range addresses[:min(len(addresses), maxPreview)] {
		target := address.String()
		if address.Area == "DB" && address.Type != "BOOL" {
			target = fmt.Sprintf("DB%d 字节 %d", address.DBNumber, address.ByteOffset)
		}
		fmt.Fprintf(&text, "\n%s → %s · %s · %d 字节", address.Original, target, address.Type, address.ByteLength())
	}
	if len(addresses) > maxPreview {
		text.WriteString("\n仅预览前 6 个点。")
	}
	return text.String()
}

func (d *Desktop) refreshConnectionDetails(s service.Snapshot) {
	if s.State != "connected" && s.Connection.Resources.ReadAt.IsZero() {
		setText(d.connectionDetails, "默认端口 102 · -1 使用系列默认 Rack/Slot", widget.MediumImportance)
		return
	}
	info := s.Connection
	route := "机架 / 槽号无法从当前 TSAP 确定"
	if info.RackSlotKnown {
		route = fmt.Sprintf("路由机架 %d · 槽号 %d", info.Rack, info.Slot)
	}
	text := fmt.Sprintf("%s · TSAP 0x%04X → 0x%04X", route, info.LocalTSAP, info.RemoteTSAP)
	resources := info.Resources
	if !resources.ReadAt.IsZero() {
		text += "\n"
		if resources.CurrentError == "" {
			current := resources.Current
			text += fmt.Sprintf("当前连接 PG %d · OS %d · 组态已建立 %d / 已配置 %d · 空闲 %d · 共享资源已用 %d", current.PG, current.OS, current.Established, current.Configured, current.Free, current.SharedUsed)
		} else {
			text += "当前连接不可用（详见日志）"
		}
		if resources.MaxError == "" {
			text += fmt.Sprintf("\n最大通信连接数 %d", resources.Maximum)
		} else {
			text += "\n最大通信连接数不可用（详见日志）"
		}
		text += " · " + resources.ReadAt.Local().Format("15:04:05")
	}
	setText(d.connectionDetails, text, widget.MediumImportance)
}

// inputs 是启动时恢复的连接与点位输入。写入值和“允许写入”不保存。
func (d *Desktop) inputs() map[string]*widget.Entry {
	return map[string]*widget.Entry{"target": d.target, "rack": d.rack, "slot": d.slot, "localTSAP": d.localTSAP, "remoteTSAP": d.remoteTSAP, "timeout": d.timeout, "vdb": d.vdb, "voffset": d.voffset, "addresses": d.addresses, "count": d.count, "interval": d.interval}
}
func (d *Desktop) inputValues() map[string]string {
	values := map[string]string{"family": d.family.Selected, "kind": d.kind.Selected}
	for k, e := range d.inputs() {
		values[k] = strings.TrimSpace(e.Text)
	}
	// 本机演示每次使用新的临时端口，下次启动不应预填。
	if s := d.snapshot; s.DemoTarget != "" && values["target"] == s.DemoTarget {
		delete(values, "target")
	}
	return values
}
func (d *Desktop) saveInputs(values map[string]string) {
	if d.parent != nil { return }
	p := d.app.Preferences()
	for k, v := range values {
		p.SetString("input."+k, v)
	}
}
func (d *Desktop) loadInputs() {
	p := d.app.Preferences()
	for k, e := range d.inputs() {
		e.SetText(p.StringWithFallback("input."+k, e.Text))
	}
	d.family.SetSelected(p.StringWithFallback("input.family", d.family.Selected))
	d.kind.SetSelected(p.StringWithFallback("input.kind", d.kind.Selected))
}
func number(e *widget.Entry, name string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(e.Text))
	if err != nil {
		return 0, fmt.Errorf("%s 须为整数", name)
	}
	return n, nil
}
func (d *Desktop) config() (service.Config, error) {
	cfg := service.DefaultConfig()
	cfg.Family = d.family.Selected
	cfg.Target = normalizePLCTarget(d.target.Text)
	var e error
	cfg.Rack, e = number(d.rack, "Rack")
	if e != nil {
		return cfg, e
	}
	cfg.Slot, e = number(d.slot, "Slot")
	if e != nil {
		return cfg, e
	}
	n, e := number(d.timeout, "超时")
	if e != nil {
		return cfg, e
	}
	cfg.Timeout = time.Duration(n) * time.Millisecond
	cfg.LocalTSAP = d.localTSAP.Text
	cfg.RemoteTSAP = d.remoteTSAP.Text
	cfg.VDB, e = number(d.vdb, "V 映射 DB")
	if e != nil {
		return cfg, e
	}
	n, e = number(d.voffset, "V 映射偏移")
	if e != nil || n < 0 || int64(n) > 1<<21-1 {
		return cfg, fmt.Errorf("V 偏移须为 0..2097151")
	}
	cfg.VOffset = uint32(n)
	return cfg, nil
}

// normalizePLCTarget is a GUI convenience; service validation remains unchanged.
func normalizePLCTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return s
	}
	if _, _, err := net.SplitHostPort(s); err == nil {
		return s
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		if ip, err := netip.ParseAddr(s[1:len(s)-1]); err == nil && ip.Is6() {
			return net.JoinHostPort(s[1:len(s)-1], "102")
		}
		return s
	}
	if ip, err := netip.ParseAddr(s); err == nil {
		return net.JoinHostPort(ip.String(), "102")
	}
	if strings.ContainsAny(s, ":/\\[] \t\r\n?#@") {
		return s
	}
	return net.JoinHostPort(s, "102")
}
