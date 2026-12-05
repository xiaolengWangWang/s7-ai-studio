package ui

import (
	"context"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"s7-ai-studio/internal/device"
	"s7-ai-studio/internal/service"
)

func openPointControlDialogForTest(t *testing.T) (*Desktop, *service.Controller, *pointControlDialog) {
	t.Helper()
	d, c := desktop(t, "")
	if err := c.StartDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	d.refresh(c.Snapshot())
	d.table.OnSelected(widget.TableCellID{Row: 0, Col: 0})
	d.showPointControlDialog()
	if d.pointControlDialog == nil {
		t.Fatal("point-control dialog was not created")
	}
	return d, c, d.pointControlDialog
}

func TestPointControlDialogDisablesWriteWhenDisconnected(t *testing.T) {
	d, c, pointDialog := openPointControlDialogForTest(t)
	pointDialog.allow.SetChecked(true)
	pointDialog.target.SetText("123")

	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	d.refresh(c.Snapshot())
	pointDialog.refresh(d)

	if !pointDialog.writeBtn.Disabled() || !strings.Contains(pointDialog.reason.Text, "连接") {
		t.Fatalf("disconnected point remained writable: disabled=%v reason=%q", pointDialog.writeBtn.Disabled(), pointDialog.reason.Text)
	}
}

func TestPointControlDialogDisablesWriteForBadQuality(t *testing.T) {
	snapshot := service.Snapshot{State: "connected", Generation: 7}
	current := device.ReadResult{Quality: "BAD"}
	reason := pointControlEligibilityReason(snapshot, 7, 0, true, current, true)
	if reason == "" {
		t.Fatal("BAD quality must disable point control")
	}
}

func TestPointControlWriteCancelDoesNotWrite(t *testing.T) {
	d, c, pointDialog := openPointControlDialogForTest(t)
	pointDialog.allow.SetChecked(true)
	pointDialog.target.SetText("123")
	pointDialog.refresh(d)
	if pointDialog.writeBtn.Disabled() {
		t.Fatalf("valid simulator point was disabled: %q", pointDialog.reason.Text)
	}

	d.confirmPointWrite(pointDialog)
	if pointDialog.confirmation == nil {
		t.Fatal("missing second confirmation")
	}
	pointDialog.confirmation.Dismiss()
	d.workers.Wait()

	if c.Snapshot().WriteResult != nil {
		t.Fatal("cancel executed a PLC write")
	}
}

func TestPointControlWriteConfirmationVerifiesReadback(t *testing.T) {
	d, c, pointDialog := openPointControlDialogForTest(t)
	pointDialog.allow.SetChecked(true)
	pointDialog.target.SetText("123")
	pointDialog.refresh(d)
	if pointDialog.writeBtn.Disabled() {
		t.Fatalf("valid simulator point was disabled: %q", pointDialog.reason.Text)
	}

	d.confirmPointWrite(pointDialog)
	if pointDialog.confirmation == nil {
		t.Fatal("missing second confirmation")
	}
	pointDialog.confirmation.Confirm()
	d.workers.Wait()
	d.refresh(c.Snapshot())

	snapshot := c.Snapshot()
	if snapshot.WriteResult == nil || snapshot.WriteResult.State != "CONFIRMED" ||
		snapshot.ControlVerification == nil || snapshot.ControlVerification.State != service.VerificationPass ||
		snapshot.Readback != "一致" {
		t.Fatalf("point-control write/readback was not verified: %+v", snapshot)
	}
}

func TestPointControlWriteRejectsStaleGeneration(t *testing.T) {
	d, c, pointDialog := openPointControlDialogForTest(t)
	pointDialog.allow.SetChecked(true)
	pointDialog.target.SetText("123")

	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	d.refresh(c.Snapshot())
	d.confirmPointWrite(pointDialog)

	if pointDialog.confirmation != nil || c.Snapshot().WriteResult != nil {
		t.Fatal("stale connection generation reached write confirmation")
	}
}

func TestPointControlWriteRejectsQualityOrSelectionChange(t *testing.T) {
	d, _, pointDialog := openPointControlDialogForTest(t)
	pointDialog.allow.SetChecked(true)
	pointDialog.target.SetText("123")

	d.selectedResultRow = -1
	d.selectedResultAddress = device.Address{}
	pointDialog.refresh(d)
	if !pointDialog.writeBtn.Disabled() || !strings.Contains(pointDialog.reason.Text, "选中") {
		t.Fatalf("changed selection remained writable: disabled=%v reason=%q", pointDialog.writeBtn.Disabled(), pointDialog.reason.Text)
	}

	snapshot := service.Snapshot{State: "connected", Generation: pointDialog.generation}
	bad := device.ReadResult{Quality: "UNKNOWN"}
	if reason := pointControlEligibilityReason(snapshot, pointDialog.generation, 0, true, bad, true); reason == "" {
		t.Fatal("UNKNOWN quality must disable point control")
	}
}

func TestPointControlDialogDefaultsToReadOnly(t *testing.T) {
	_, _, pointDialog := openPointControlDialogForTest(t)
	if pointDialog.allow.Checked || pointDialog.target.Text != "" || !pointDialog.writeBtn.Disabled() {
		t.Fatal("point control must start with an empty target and write permission disabled")
	}
}


func TestPointControlDialogSnapshot(t *testing.T) {
	d, _, _ := openPointControlDialogForTest(t)
	d.Window().Resize(fyne.NewSize(1180, 820))
	d.Window().Canvas().Content().Resize(fyne.NewSize(1180, 820))
	saveUISnapshot(t, d, "point-control-dialog")
}
