package ui

import (
	"context"
	"testing"

	"fyne.io/fyne/v2/widget"
)

func TestNormalizePLCTarget(t *testing.T) {
	for raw, want := range map[string]string{
		"192.168.1.2":"192.168.1.2:102",
		"  plc-gateway  ":"plc-gateway:102",
		"plc:1102":"plc:1102",
		"2001:db8::1":"[2001:db8::1]:102",
		"[2001:db8::1]":"[2001:db8::1]:102",
		"[2001:db8::1]:1102":"[2001:db8::1]:1102",
		"http://plc":"http://plc",
		"":"", "plc:":"plc:",
	} {
		if got := normalizePLCTarget(raw); got != want {
			t.Errorf("%q => %q, want %q", raw, got, want)
		}
	}
}

func TestControlFromSelectedResultKeepsReadAddresses(t *testing.T) {
	d, c := desktop(t, "")
	if err := c.StartDemo(context.Background()); err != nil { t.Fatal(err) }
	d.refresh(c.Snapshot())
	d.addresses.SetText("DB1.DBD0, DB1.DBD4")
	d.table.OnSelected(widget.TableCellID{Row:0, Col:0})
	if d.useSelectedBtn.Disabled() || d.confirmation != nil || c.Snapshot().WriteResult != nil {
		t.Fatal("selection should only enable staging")
	}
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("987")
	d.stageSelectedControl()
	if d.controlPoint == nil || d.controlPoint.Address != "DB1.DBD0" || d.controlPoint.Type != "DINT" ||
		d.addresses.Text != "DB1.DBD0, DB1.DBD4" || d.writeValue.Text != "" || d.allowWrite.Checked {
		t.Fatal("staging changed read inputs or carried write intent")
	}
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("123")
	d.confirmWrite()
	if d.confirmation == nil { t.Fatal("missing confirmation") }
	d.confirmation.Dismiss()
	if c.Snapshot().WriteResult != nil { t.Fatal("cancel executed write") }
	d.confirmWrite()
	d.confirmation.Confirm()
	d.workers.Wait()
	d.refresh(c.Snapshot())
	s := c.Snapshot()
	if s.Readback != "一致" || len(s.Results) != 1 || d.rows[0][3] != "123" {
		t.Fatalf("selected point write/readback failed: %v", d.rows)
	}
	d.useReadControl()
	if d.controlPoint != nil || d.allowWrite.Checked || d.writeValue.Text != "" || !d.writeBtn.Disabled() {
		t.Fatal("return to read address must clear write intent")
	}
}

func TestSelectedControlInvalidatedOnConnectionChange(t *testing.T) {
	d, c := desktop(t, "")
	if err := c.StartDemo(context.Background()); err != nil { t.Fatal(err) }
	d.refresh(c.Snapshot())
	d.table.OnSelected(widget.TableCellID{Row:0, Col:0})
	d.stageSelectedControl()
	if d.controlPoint == nil { t.Fatal("missing staged point") }
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("321")
	if err := c.Disconnect(); err != nil { t.Fatal(err) }
	d.refresh(c.Snapshot())
	if d.controlPoint != nil || d.allowWrite.Checked || d.writeValue.Text != "" || !d.writeBtn.Disabled() {
		t.Fatal("old connection write intent retained")
	}
}

func TestIndependentControlAddressAndEncoding(t *testing.T) {
	d, c := desktop(t, "")
	if err := c.StartDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	d.refresh(c.Snapshot())
	d.addresses.SetText("DB1.DBD0, DB1.DBD4")
	d.writeAddress.SetText("DB1.DBD0")
	d.writeKind.SetSelected("DINT")
	d.allowWrite.SetChecked(true)
	d.writeValue.SetText("123")
	d.confirmWrite()
	if d.confirmation == nil || c.Snapshot().WriteResult != nil {
		t.Fatal("preview must not issue a write")
	}
	d.confirmation.Dismiss()
	d.confirmWrite()
	d.confirmation.Confirm()
	d.workers.Wait()
	d.refresh(c.Snapshot())
	if c.Snapshot().Readback != "一致" || d.addresses.Text != "DB1.DBD0, DB1.DBD4" {
		t.Fatal("direct control did not verify or changed read addresses")
	}
	d.writeAddress.SetText("DB1.DBD4")
	if d.allowWrite.Checked || d.writeValue.Text != "" {
		t.Fatal("address change must clear old intent")
	}
}

func TestControlHexPreview(t *testing.T) {
	if got := controlHex([]byte{0, 0, 0, 123}); got != "00 00 00 7B" {
		t.Fatal(got)
	}
}
