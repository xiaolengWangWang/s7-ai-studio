package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/recorder"
	"strings"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

const historySessionLimit = 100
const historyPacketLimit = 500
const historyEventLimit = 100
const historyTrendPacketLimit = 5000

func (d *Desktop) historyPanel() fyne.CanvasObject {
	files := widget.NewSelect(nil, nil);files.PlaceHolder = "选择记录文件"
	sessions := widget.NewSelect(nil, nil);sessions.PlaceHolder = "选择会话"
	status := widget.NewLabel("点击“刷新文件”查看已归档的报文。")
	detail := widget.NewLabel("");detail.Selectable = true;detail.TextStyle = fyne.TextStyle{Monospace: true}
	copyDetail := widget.NewButton("复制详情", func() { d.app.Clipboard().SetContent(detail.Text) });copyDetail.Disable()
	var showEvents, exportSession, historyTrend, exportAI, protocolSearch *widget.Button
	var packets []device.Event
	var archived []recorder.Session
	paths := make(map[string]string)
	list := widget.NewList(func() int { return len(packets) }, func() fyne.CanvasObject {label := widget.NewLabel("");label.Truncation = fyne.TextTruncateEllipsis;return label}, func(id widget.ListItemID, object fyne.CanvasObject) {
		p := packets[id];object.(*widget.Label).SetText(fmt.Sprintf("%s %s #%d %s %s",p.Time.Local().Format("15:04:05.000"), p.Dir, p.RequestID, packetOperation(p.Operation), p.Status))
	})
	list.OnSelected = func(id widget.ListItemID) {if id >= 0 && id < len(packets) {detail.SetText(packetText(packets[id]));copyDetail.Enable()}}
	clearPackets := func() {showEvents.Disable();exportSession.Disable();historyTrend.Disable();protocolSearch.Disable();list.UnselectAll();packets = nil;list.Refresh();detail.SetText("");copyDetail.Disable()}
	var query uint64
	load := func(message string, work func() (func(), error)) {
		query++;id := query;status.SetText(message)
		d.run(func(ctx context.Context) error {apply, err := work();fyne.Do(func() {if ctx.Err() != nil || id != query {return};if err != nil {status.SetText(err.Error());return};apply()});return nil})
	}
	loadSessions := func(name string) {
		clearPackets();sessions.ClearSelected();sessions.SetOptions(nil);archived = nil;file := paths[name];if file == "" {return}
		load("正在读取会话…", func() (func(), error) {
			result, err := d.controller.HistorySessions(file, historySessionLimit)
			return func() {archived = result;options := make([]string, len(result));for i, s := range result {options[i] = fmt.Sprintf("%s · %s · #%d", s.Start.Local().Format("01-02 15:04:05"), s.Target, s.ID)};sessions.SetOptions(options);status.SetText(fmt.Sprintf("显示 %d 个会话，最多 %d 个。", len(result), historySessionLimit))}, err
		})
	}
	files.OnChanged = func(name string) { loadSessions(name); if paths[name] != "" { exportAI.Enable() } else { exportAI.Disable() } }
	showEvents = widget.NewButton("会话日志", func() {
		index := sessions.SelectedIndex();if index < 0 || index >= len(archived) {return}
		file, s := paths[files.Selected], archived[index]
		d.run(func(ctx context.Context) error {
			events, err := d.controller.HistoryEvents(file, s.ID, historyEventLimit);if err != nil {return err}
			var out strings.Builder
			for _, event := range events {fmt.Fprintf(&out, "%s · %s\n%s\n", event.Time.Local().Format("2006-01-02 15:04:05"), event.Kind, event.Detail);if event.Analysis != "" {fmt.Fprintln(&out, event.Analysis)};out.WriteByte('\n')}
			if len(events) == 0 {out.WriteString("此会话没有归档日志。")}
			fyne.Do(func() {if ctx.Err() != nil || files.Selected == "" || paths[files.Selected] != file || sessions.SelectedIndex() != index {return};label := widget.NewLabel(out.String());label.Wrapping, label.Selectable = fyne.TextWrapWord, true;view := container.NewVScroll(label);view.SetMinSize(fyne.NewSize(520, 300));dialog.ShowCustom(fmt.Sprintf("会话日志 · 最近 %d 条", historyEventLimit), "关闭", view, d.win)})
			return nil
		})
	})
	showEvents.Disable()
	exportSession = widget.NewButton("导出会话", func() {
		index := sessions.SelectedIndex();if index < 0 || index >= len(archived) {return}
		file, s := paths[files.Selected], archived[index]
		d.run(func(ctx context.Context) error {
			events, err := d.controller.HistoryEvents(file, s.ID, exportEventLimit);if err != nil {return err}
			packets, err := d.controller.HistoryPackets(file, s.ID, exportPacketLimit);if err != nil {return err}
			content := formatHistoryExport(file, s, events, packets)
			fyne.Do(func() {if ctx.Err() == nil {d.saveHistoryExport(content)}});return nil
		})
	})
	exportSession.Disable()
	historyTrend = widget.NewButton("历史趋势…",func(){
		index:=sessions.SelectedIndex();if index<0||index>=len(archived){return}
		file,s:=paths[files.Selected],archived[index]
		d.run(func(ctx context.Context)error{
			result,err:=d.controller.HistoryPackets(file,s.ID,historyTrendPacketLimit);if err!=nil{return err}
			t:=trendFromPackets(s.Target,uint64(s.ID),result);t.truncated=len(result)>=historyTrendPacketLimit
			fyne.Do(func(){if ctx.Err()==nil&&files.Selected!=""&&paths[files.Selected]==file&&sessions.SelectedIndex()==index{
				if len(t.order)==0{dialog.ShowInformation("历史趋势","当前会话没有可用的已归档读取结果。",d.win);return}
				d.showTrendBuffer(t,false,"历史会话 · "+filepath.Base(file))
			}})
			return nil
		})
	})
	historyTrend.Disable()
	exportAI = widget.NewButton("AI诊断包", func() { if file := paths[files.Selected]; file != "" { d.saveAIDiagnostic(file) } })
	exportAI.Disable()
	protocolSearch = widget.NewButton("S7筛选…",func(){
		index:=sessions.SelectedIndex()
		if index<0||index>=len(archived){return}
		file,session:=paths[files.Selected],archived[index]
		area:=widget.NewSelect([]string{"DB","M","I","Q"},nil)
		area.PlaceHolder="全部区域"
		db:=widget.NewEntry();db.SetPlaceHolder("可选，例如 1")
		offset:=widget.NewEntry();offset.SetPlaceHolder("可选，例如 520")
		ref:=widget.NewEntry();ref.SetPlaceHolder("可选，十进制 PDU 引用")
		dialog.ShowForm("S7 专属报文查询","查询","取消",[]*widget.FormItem{
			widget.NewFormItem("区域",area),widget.NewFormItem("DB 编号",db),
			widget.NewFormItem("字节偏移",offset),widget.NewFormItem("PDU 引用",ref),
		},func(ok bool){
			if !ok{return}
			f:=recorder.S7PacketFilter{SessionID:session.ID,Area:area.Selected,Limit:500}
			parse:=func(input string,bits int)(uint64,error){return strconv.ParseUint(strings.TrimSpace(input),10,bits)}
			if strings.TrimSpace(db.Text)!=""{v,err:=parse(db.Text,16);if err!=nil{dialog.ShowError(fmt.Errorf("DB 编号无效: %w",err),d.win);return};n:=uint16(v);f.DBNumber=&n}
			if strings.TrimSpace(offset.Text)!=""{v,err:=parse(offset.Text,32);if err!=nil{dialog.ShowError(fmt.Errorf("字节偏移无效: %w",err),d.win);return};n:=uint32(v);f.ByteOffset=&n}
			if strings.TrimSpace(ref.Text)!=""{v,err:=parse(ref.Text,16);if err!=nil{dialog.ShowError(fmt.Errorf("PDU 引用无效: %w",err),d.win);return};n:=uint16(v);f.PDUReference=&n}
			d.run(func(ctx context.Context)error{
				rows,err:=d.controller.HistoryS7Packets(ctx,file,f);if err!=nil{return err}
				var out strings.Builder
				for _,m:=range rows{
					pdu:="—";if m.PDUReference.Valid{pdu=strconv.FormatInt(m.PDUReference.Int64,10)}
					fmt.Fprintf(&out,"#%d · %s · %s · %s · PDU %s\n",m.PacketID,m.Direction,m.Operation,m.Status,pdu)
				}
				if len(rows)==0{out.WriteString("没有匹配报文。")}
				fyne.Do(func(){
					if ctx.Err()!=nil||paths[files.Selected]!=file||sessions.SelectedIndex()!=index{return}
					label:=widget.NewLabel(out.String());label.Selectable=true
					view:=container.NewVScroll(label);view.SetMinSize(fyne.NewSize(520,300))
					dialog.ShowCustom(fmt.Sprintf("S7 查询 · %d 条（最多 500 条）",len(rows)),"关闭",view,d.win)
				})
				return nil
			})
		},d.win)
	})
	protocolSearch.Disable()
	sessions.OnChanged = func(name string) {
		clearPackets();index := sessions.SelectedIndex();if name == "" || index < 0 || index >= len(archived) {return}
		file, s := paths[files.Selected], archived[index];showEvents.Enable();exportSession.Enable();historyTrend.Enable();if strings.HasPrefix(filepath.Base(file),"s7-v1600-"){protocolSearch.Enable()}
		load("正在读取报文…", func() (func(), error) {
			result, err := d.controller.HistoryPackets(file, s.ID, historyPacketLimit)
			return func() {packets = result;list.Refresh();status.SetText(fmt.Sprintf("显示 %d / %d 条归档报文（最近 %d 条）· 会话异常报文 %d",len(result), max(s.Packets, len(result)), historyPacketLimit, s.Errors))}, err
		})
	}
	refresh := widget.NewButton("刷新文件", func() {
		selected := files.Selected;clearPackets();sessions.ClearSelected();sessions.SetOptions(nil);archived = nil
		load("正在查找记录文件…", func() (func(), error) {
			result, err := d.controller.HistoryFiles()
			return func() {paths = make(map[string]string, len(result));names := make([]string, len(result));for i, path := range result {names[i] = filepath.Base(path);paths[names[i]] = path};files.ClearSelected();files.SetOptions(names)
				if len(names) == 0 {status.SetText("暂无记录文件。")} else if paths[selected] != "" {files.SetSelected(selected)} else {files.SetSelected(names[0])}
			}, err
		})
	})
	top := container.NewBorder(nil, nil, refresh, copyDetail, files)
	top=container.NewVBox(top,container.NewBorder(nil,nil,nil,container.NewHBox(showEvents,exportSession,historyTrend,exportAI,protocolSearch),sessions),status)
	split := container.NewHSplit(list, container.NewScroll(detail));split.Offset = .42
	return container.NewBorder(top, nil, nil, nil, split)
}
