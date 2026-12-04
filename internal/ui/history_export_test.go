package ui

import (
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/recorder"
	"strings"
	"testing"
	"time"
)

func TestFormatHistoryExport(t *testing.T) {
	session := recorder.Session{ID: 42, Target: "192.0.2.1:102", Start: time.Unix(1, 0)}
	text := formatHistoryExport("archive.sqlite3", session, []recorder.Event{{Kind: recorder.EventConnectFail, Detail: "连接被拒绝"}}, nil)
	for _, want := range []string{"archive.sqlite3", "会话 ID：42", "192.0.2.1:102", "连接被拒绝", "无归档报文", "跨文件续写"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	packets := make([]device.Event, exportPacketLimit)
	packets[0] = device.Event{Dir: device.DirTX, ConnectionID: "abc", RequestID: 7, Raw: []byte{1, 2}}
	packets[1] = device.Event{Dir: device.DirRX, ConnectionID: "abc", RequestID: 7, Raw: []byte{3, 4}}
	text = formatHistoryExport("a", session, nil, packets)
	for _, want := range []string{"可能已截断", "方向：TX", "方向：RX", "请求 ID：7", "01 02", "03 04"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestWriteHistoryTextUsesUTF8BOMAndCRLF(t *testing.T) {
	var out strings.Builder
	if err := writeHistoryText(&out, "会话\r\n报文\n"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "\ufeff会话\r\n报文\r\n" {
		t.Fatalf("export encoding = %q", out.String())
	}
}
