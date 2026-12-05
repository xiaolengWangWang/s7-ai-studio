package ui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
)

func TestPointClickTrackerRecognizesSamePositionDoubleClick(t *testing.T) {
	tracker := pointClickTracker{}
	position := fyne.NewPos(18, 24)
	start := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	if row, double := tracker.mouseDown(position, start); double || row != -1 {
		t.Fatalf("first click = (%d, %v), want (-1, false)", row, double)
	}
	tracker.selectRow(2)

	if row, double := tracker.mouseDown(position, start.Add(300*time.Millisecond)); !double || row != 2 {
		t.Fatalf("second click = (%d, %v), want (2, true)", row, double)
	}
	if row, double := tracker.mouseDown(position, start.Add(350*time.Millisecond)); double || row != -1 {
		t.Fatalf("third click reused a completed double-click: (%d, %v)", row, double)
	}
}

func TestPointClickTrackerRejectsDifferentPosition(t *testing.T) {
	tracker := pointClickTracker{}
	start := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tracker.mouseDown(fyne.NewPos(10, 10), start)
	tracker.selectRow(1)

	if row, double := tracker.mouseDown(fyne.NewPos(16, 10), start.Add(100*time.Millisecond)); double || row != -1 {
		t.Fatalf("different position = (%d, %v), want (-1, false)", row, double)
	}
}

func TestPointClickTrackerRejectsExpiredClick(t *testing.T) {
	tracker := pointClickTracker{}
	position := fyne.NewPos(10, 10)
	start := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tracker.mouseDown(position, start)
	tracker.selectRow(0)

	if row, double := tracker.mouseDown(position, start.Add(451*time.Millisecond)); double || row != -1 {
		t.Fatalf("expired click = (%d, %v), want (-1, false)", row, double)
	}
}

func TestPointClickTrackerDoesNotReuseRowAfterHeaderClick(t *testing.T) {
	tracker := pointClickTracker{}
	position := fyne.NewPos(12, 4) // Header click: no data row is selected.
	start := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	tracker.mouseDown(position, start)

	if row, double := tracker.mouseDown(position, start.Add(120*time.Millisecond)); double || row != -1 {
		t.Fatalf("header click opened row (%d, %v)", row, double)
	}
}

func TestDoubleClickUsesFilteredSnapshotIndex(t *testing.T) {
	visibleRows := []int{4, 2, 3}
	got, ok := resultIndexForVisibleRow(1, visibleRows, 5)
	if !ok || got != 2 {
		t.Fatalf("visible row 1 mapped to (%d, %v), want (1, true)", got, ok)
	}
}

func TestDoubleClickRejectsStaleFilteredSnapshotIndex(t *testing.T) {
	for _, visibleRow := range []int{-1, 2, 3} {
		if got, ok := resultIndexForVisibleRow(visibleRow, []int{4, 1, 8}, 5); ok {
			t.Errorf("visible row %d unexpectedly mapped to snapshot row %d", visibleRow, got)
		}
	}
}
