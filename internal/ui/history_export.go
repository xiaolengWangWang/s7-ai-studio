package ui

import (
	"bufio"
	"fmt"
	"io"
	"path/filepath"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/recorder"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

const exportPacketLimit = 5000
const exportEventLimit = 1000

// formatHistoryExport includes all retained packets, rather than guessing which
// packet belongs to a log with no request identifier.
func formatHistoryExport(file string, session recorder.Session, events []recorder.Event, packets []device.Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "S7 故障会话导出\n记录文件：%s\n会话 ID：%d\n目标：%s\n协议：%s\n开始：%s\n", file, session.ID, session.Target, session.Protocol, session.Start.Local().Format("2006-01-02 15:04:05.000"))
	if session.End.IsZero() {
		b.WriteString("结束：未记录（可能仍在运行或异常退出）\n")
	} else {
		fmt.Fprintf(&b, "结束：%s\n", session.End.Local().Format("2006-01-02 15:04:05.000"))
	}
	fmt.Fprintf(&b, "\n连接参数以归档日志和握手报文可解析内容为准；未记录的参数无法还原。\n日志最多最近 %d 条；本次读取 %d 条", exportEventLimit, len(events))
	if len(events) >= exportEventLimit {
		b.WriteString("（可能已截断）")
	}
	fmt.Fprintf(&b, "。\n报文最多最近 %d 条；本次读取 %d 条", exportPacketLimit, len(packets))
	if len(packets) >= exportPacketLimit {
		b.WriteString("（可能已截断）")
	}
	b.WriteString("。仅包含所选文件中的会话；跨文件续写记录需分别导出。\n\n会话日志\n")
	if len(events) == 0 {
		b.WriteString("（无归档日志）\n")
	}
	for _, e := range events {
		fmt.Fprintf(&b, "\n%s · %s\n%s\n", e.Time.Local().Format("2006-01-02 15:04:05.000"), e.Kind, e.Detail)
		if e.Analysis != "" {
			fmt.Fprintln(&b, e.Analysis)
		}
		if len(e.TX) > 0 {
			fmt.Fprintf(&b, "日志附带 TX：% X\n", e.TX)
		}
		if len(e.RX) > 0 {
			fmt.Fprintf(&b, "日志附带 RX：% X\n", e.RX)
		}
	}
	b.WriteString("\n会话报文（时间顺序）\n")
	if len(packets) == 0 {
		b.WriteString("（无归档报文）\n")
	}
	for _, p := range packets {
		b.WriteString("\n")
		// Keep protocol headers and raw bytes, without expanding large point arrays.
		p.Targets = nil
		p.Results = nil
		b.WriteString(packetText(p))
		b.WriteString("\n")
	}
	return b.String()
}

func (d *Desktop) saveHistoryExport(content string) {
	save := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, d.win)
			return
		}
		if w == nil {
			return
		}
		d.workerMu.Lock()
		if d.stopped {
			d.workerMu.Unlock()
			_ = w.Close()
			return
		}
		d.workers.Add(1)
		d.workerMu.Unlock()
		go func() {
			defer d.workers.Done()
			writeErr := writeHistoryText(w, content)
			closeErr := w.Close()
			if writeErr == nil {
				writeErr = closeErr
			}
			if writeErr != nil {
				fyne.Do(func() {
					if d.ctx.Err() == nil {
						dialog.ShowError(writeErr, d.win)
					}
				})
			}
		}()
	}, d.win)
	save.SetFileName("故障会话.txt")
	save.SetFilter(storage.NewExtensionFileFilter([]string{".txt"}))
	save.SetConfirmText("导出")
	save.Show()
}


func (d *Desktop) saveAIDiagnostic(databasePath string) {
	save := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil { dialog.ShowError(err, d.win); return }
		if w == nil { return }
		d.workerMu.Lock()
		if d.stopped { d.workerMu.Unlock(); _ = w.Close(); return }
		d.workers.Add(1)
		d.workerMu.Unlock()
		go func() {
			defer d.workers.Done()
			data, writeErr := recorder.AIDiagnosticJSON(databasePath)
			if writeErr == nil { _, writeErr = w.Write(data) }
			closeErr := w.Close()
			if writeErr == nil { writeErr = closeErr }
			if writeErr != nil {
				fyne.Do(func() { if d.ctx.Err() == nil { dialog.ShowError(writeErr, d.win) } })
			}
		}()
	}, d.win)
	base := strings.TrimSuffix(filepath.Base(databasePath), filepath.Ext(databasePath))
	save.SetFileName(base + ".ai.json")
	save.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
	save.SetConfirmText("导出")
	save.Show()
}

func writeHistoryText(w io.Writer, content string) error {
	out := bufio.NewWriter(w)
	if _, err := out.WriteString("\ufeff"); err != nil {
		return err
	}
	for len(content) > 0 {
		line, rest, newline := strings.Cut(content, "\n")
		if _, err := out.WriteString(strings.TrimSuffix(line, "\r")); err != nil {
			return err
		}
		if newline {
			if _, err := out.WriteString("\r\n"); err != nil {
				return err
			}
		}
		content = rest
	}
	return out.Flush()
}
