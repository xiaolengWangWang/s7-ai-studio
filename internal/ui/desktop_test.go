package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"image/png"
	"os"
	"path/filepath"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
	"s7-ai-studio/platform"
	"strings"
	"testing"
	"unicode/utf8"
)

func desktop(t *testing.T, dir string) (*Desktop, *service.Controller) {
	t.Helper()
	a := test.NewApp()
	platform.ConfigureApp(a)
	if dir == "" {
		dir = t.TempDir()
	}
	c := service.New(service.Options{RecordDir: dir})
	d := NewDesktop(a, c, "0.2.0")
	t.Cleanup(func() { d.Shutdown(); d.Window().Close(); a.Quit() })
	return d, c
}
func TestDesktopReadOnlyByDefault(t *testing.T) {
	d, _ := desktop(t, "")
	if !d.writeBtn.Disabled() || !d.readBtn.Disabled() || d.allowWrite.Checked {
		t.Fatal("write or disconnected read enabled")
	}
	if !strings.Contains(d.heading.Text, "0.2.0") || !strings.Contains(d.heading.Text, "正式版") || strings.Contains(d.heading.Text, "预览") {
		t.Fatal("missing official version label")
	}
}

func TestEmbeddedHelpIsReadableUTF8(t *testing.T) {
	if !utf8.ValidString(helpMarkdown) || strings.ContainsRune(helpMarkdown, 0) ||
		!strings.HasPrefix(helpMarkdown, "# S7 AI Studio 帮助手册") {
		t.Fatal("embedded help must contain the readable UTF-8 manual")
	}
}

func TestSMARTPointPreviewUsesConfiguredMapping(t *testing.T) {
	d, c := desktop(t, "")
	d.family.SetSelected("s7-200-smart")
	d.target.SetText("127.0.0.1:102")
	d.localTSAP.SetText("10.00")
	d.remoteTSAP.SetText("03.00")
	d.addresses.SetText("V520, DB1.X0.2")
	d.kind.SetSelected("LREAL")
	cfg, err := d.config()
	if err != nil {
		t.Fatal(err)
	}
	info, err := cfg.CheckConnectionConfig()
	if err != nil || info.LocalTSAP != 0x1000 || info.RemoteTSAP != 0x0300 || info.VMapping.DB != 1 {
		t.Fatalf("SMART settings = %+v, %v", info, err)
	}
	text := d.pointAddressPreview(cfg)
	for _, want := range []string{"V520 → DB1 字节 520 · LREAL · 8 字节", "DB1.X0.2 → DB1.DBX0.2 · BOOL · 1 字节"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
	if c.Snapshot().State != "disconnected" {
		t.Fatal("configuration preview attempted a connection")
	}
}
func TestDesktopDemoAndWriteConfirmation(t *testing.T) {
	d, c := desktop(t, "")
	test.Tap(d.demoBtn)
	d.workers.Wait()
	d.refresh(c.Snapshot())
	if len(d.rows) != 1 || d.rows[0][3] != "42" {
		t.Fatalf("demo rows %v", d.rows)
	}
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("123")
	test.Tap(d.writeBtn)
	if d.confirmation == nil {
		t.Fatal("no confirmation")
	}
	d.confirmation.Dismiss()
	d.workers.Wait()
	if c.Snapshot().WriteResult != nil {
		t.Fatal("cancel wrote")
	}
	test.Tap(d.writeBtn)
	d.confirmation.Confirm()
	d.workers.Wait()
	d.refresh(c.Snapshot())
	if !strings.Contains(d.writeStatus.Text, "CONFIRMED") || !strings.Contains(d.writeStatus.Text, "一致") || d.rows[0][3] != "123" {
		t.Fatalf("write status %q rows %v", d.writeStatus.Text, d.rows)
	}
}
func TestDesktopQueriesDemoConnectionResources(t *testing.T) {
	d, c := desktop(t, "")
	if !d.diagnosticsBtn.Disabled() {
		t.Fatal("connection query enabled before connect")
	}
	test.Tap(d.demoBtn)
	d.workers.Wait()
	d.refresh(c.Snapshot())
	if d.diagnosticsBtn.Disabled() || !strings.Contains(d.connectionDetails.Text, "路由机架 0 · 槽号 2") {
		t.Fatalf("connection controls: %q", d.connectionDetails.Text)
	}
	test.Tap(d.diagnosticsBtn)
	d.workers.Wait()
	d.refresh(c.Snapshot())
	for _, want := range []string{"共享资源已用 1", "空闲 31", "最大通信连接数 32"} {
		if !strings.Contains(d.connectionDetails.Text, want) {
			t.Fatalf("missing %q in %q", want, d.connectionDetails.Text)
		}
	}
	if len(c.Snapshot().ConnectionPackets) != 8 {
		t.Fatalf("connection packets: %d", len(c.Snapshot().ConnectionPackets))
	}
	d.packetFilter = "读取"
	d.refreshPackets()
	if len(d.shownPackets) != 2 {
		t.Fatalf("read packets: %d", len(d.shownPackets))
	}
	d.packets.Select(1)
	for _, want := range []string{"DB1.DBD0", "值：42", "真实报文字节"} {
		if !strings.Contains(d.wire.Text, want) {
			t.Fatalf("missing %q in %q", want, d.wire.Text)
		}
	}
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	d.refresh(c.Snapshot())
	if !d.diagnosticsBtn.Disabled() || strings.Contains(d.connectionDetails.Text, "共享资源已用") {
		t.Fatalf("stale connection resources: %q", d.connectionDetails.Text)
	}
}
func TestDesktopResultsAndRecordingError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	os.WriteFile(path, []byte("x"), 0600)
	d, c := desktop(t, path)
	if !strings.Contains(d.recordStatus.Text, "失败") {
		t.Fatal("record error hidden")
	}
	if e := c.StartDemo(context.Background()); e != nil {
		t.Fatal(e)
	}
	d.refresh(service.Snapshot{Revision: 100, State: "connected", Results: c.Snapshot().Results, RecordError: "disk full"})
	if !strings.Contains(d.recordStatus.Text, "disk full") {
		t.Fatal("save error hidden")
	}
	for _, tc := range []struct{ typ, input string }{{"BOOL", "false"}, {"REAL", "0"}, {"LINT", "-9223372036854775808"}} {
		p := service.Point{Address: "DB1.DBB8", Type: device.DataType(tc.typ), Count: 1}
		if e := c.Write(context.Background(), service.WriteRequest{Point: p, Value: tc.input, Generation: c.Snapshot().Generation}, true); e != nil {
			t.Fatal(e)
		}
		s := c.Snapshot()
		s.Revision += 200
		d.refresh(s)
		if d.rows[0][3] != tc.input {
			t.Fatalf("%s lost: %v", tc.typ, d.rows)
		}
	}
}
func TestDesktopCompactLayout(t *testing.T) {
	d, c := desktop(t, "")
	if e := c.StartDemo(context.Background()); e != nil {
		t.Fatal(e)
	}
	d.refresh(c.Snapshot())
	d.Window().Resize(fyne.NewSize(1000, 720))
	d.Window().Canvas().Content().Resize(fyne.NewSize(1000, 720))
	im := d.Window().Canvas().Capture()
	if im.Bounds().Dx() < 900 || d.readBtn.Hidden || d.writeBtn.Hidden {
		t.Fatal("unusable compact layout")
	}
	dir := os.Getenv("S7_AI_SNAPSHOT")
	if dir == "" {
		dir = t.TempDir()
	}
	os.MkdirAll(dir, 0755)
	f, e := os.Create(filepath.Join(dir, "windows-gui.png"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
}

func TestDesktopFitsHighDPIWorkArea(t *testing.T) {
	d, _ := desktop(t, "")
	var expand func(fyne.CanvasObject)
	expand = func(o fyne.CanvasObject) {
		switch o := o.(type) {
		case *widget.Accordion:
			o.Open(0)
		case *fyne.Container:
			for _, child := range o.Objects {
				expand(child)
			}
		case *container.Scroll:
			expand(o.Content)
		}
	}
	size := platform.FitSize(fyne.NewSize(1180, 820), 1366, 728, 1.5)
	for _, expanded := range []bool{false, true} {
		if expanded {
			expand(d.Window().Content())
		}
		min := d.Window().Content().MinSize()
		if min.Width > size.Width || min.Height > size.Height {
			t.Fatalf("expanded=%v: minimum %v exceeds available high-DPI size %v", expanded, min, size)
		}
		d.Window().Resize(size)
		if got := d.Window().Canvas().Size(); got.Width > size.Width || got.Height > size.Height {
			t.Fatalf("window exceeds desktop: %v > %v", got, size)
		}
	}
}

func TestAdvancedDefaultsAndTelegrafReadMode(t *testing.T) {
	d, _ := desktop(t, "")
	if d.localTSAP.Text != "0x0100" || d.timeout.Text != "2000" {
		t.Fatalf("initial defaults = local=%q timeout=%q", d.localTSAP.Text, d.timeout.Text)
	}
	d.family.SetSelected("s7-200")
	if d.localTSAP.Text != "0x0100" || d.remoteTSAP.Text != "10.02" || d.vdb.Text != "1" || d.voffset.Text != "0" {
		t.Fatalf("s7-200 defaults = local=%q remote=%q vdb=%q voffset=%q", d.localTSAP.Text, d.remoteTSAP.Text, d.vdb.Text, d.voffset.Text)
	}
	d.target.SetText("127.0.0.1:1102")
	d.readMode.SetSelected(readModeLabelTelegraf)
	cfg, err := d.config()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ReadMode != "telegraf" || cfg.VDB != 1 || cfg.RemoteTSAP != "10.02" {
		t.Fatalf("config = %+v", cfg)
	}
	if _, err := cfg.CheckConnectionConfig(); err != nil {
		t.Fatalf("CheckConnectionConfig: %v", err)
	}
}

func TestSmallScaledWorkspace(t *testing.T) {
	d, _ := desktop(t, "")
	for _, scale := range []float32{1, 1.25, 1.5} {
		size := platform.FitSize(fyne.NewSize(1180, 820), 800, 600, scale)
		d.Window().Resize(size)
		minimum := d.Window().Content().MinSize()
		if minimum.Width > size.Width || minimum.Height > size.Height {
			t.Fatalf("scale %v: workspace minimum %v exceeds %v", scale, minimum, size)
		}
		if d.readBtn.Hidden || d.writeBtn.Hidden {
			t.Fatal("small windows must retain read and write controls")
		}
	}
}
