package ui

import (
	"time"

	"fyne.io/fyne/v2"
	desktopdriver "fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

const (
	resultDoubleClickInterval = 450 * time.Millisecond
	resultDoubleClickDistance = 5
)

// pointClickTracker recognizes a primary-button double click on the same
// selected data row. A non-data click clears the selection before the next tap.
type pointClickTracker struct {
	lastPosition fyne.Position
	lastAt       time.Time
	hasLast      bool
	selectedRow  int
}

func (t *pointClickTracker) selectRow(row int) {
	if row < 0 {
		t.selectedRow = -1
		return
	}
	t.selectedRow = row
}

func (t *pointClickTracker) clearSelection() {
	t.selectedRow = -1
}

func (t *pointClickTracker) mouseDown(position fyne.Position, now time.Time) (int, bool) {
	dx := position.X - t.lastPosition.X
	dy := position.Y - t.lastPosition.Y
	elapsed := now.Sub(t.lastAt)
	if t.hasLast && t.selectedRow >= 0 &&
		elapsed >= 0 && elapsed <= resultDoubleClickInterval &&
		dx*dx+dy*dy <= resultDoubleClickDistance*resultDoubleClickDistance {
		row := t.selectedRow
		t.hasLast = false
		t.selectedRow = -1
		return row, true
	}

	t.lastPosition = position
	t.lastAt = now
	t.hasLast = true
	t.selectedRow = -1
	return -1, false
}

// resultTable keeps the existing Fyne table API while adding desktop
// double-click recognition. Single clicks continue to select rows normally.
type resultTable struct {
	*widget.Table
	tracker         pointClickTracker
	onDoubleClick   func(visibleRow int)
	pendingDouble   bool
	pendingDoubleRow int
}

func newResultTable(length func() (rows int, cols int), create func() fyne.CanvasObject, update func(widget.TableCellID, fyne.CanvasObject)) *resultTable {
	return &resultTable{
		Table:   widget.NewTable(length, create, update),
		tracker: pointClickTracker{selectedRow: -1},
	}
}

func (t *resultTable) MouseDown(event *desktopdriver.MouseEvent) {
	t.pendingDouble = false
	if event.Button != desktopdriver.MouseButtonPrimary {
		// A secondary click must break the primary-button double-click sequence;
		// otherwise a later primary click can accidentally open the prior row.
		t.tracker.hasLast = false
		t.tracker.clearSelection()
		t.Table.MouseDown(event)
		return
	}

	row, double := t.tracker.mouseDown(event.Position, time.Now())
	if double {
		t.pendingDouble = true
		t.pendingDoubleRow = row
	} else {
		// Clear the old selection so a repeated click on the same cell still
		// produces OnSelected and refreshes the selected-row tracker.
		t.Table.UnselectAll()
	}
	t.Table.MouseDown(event)
}

// Tapped validates the second click against the actual cell hit. This avoids
// opening the previously selected point when a near-boundary second click lands
// on a header, blank area, or a different data row.
func (t *resultTable) Tapped(event *fyne.PointEvent) {
	if !t.pendingDouble {
		t.Table.Tapped(event)
		return
	}
	row := t.pendingDoubleRow
	t.pendingDouble = false
	t.Table.UnselectAll()
	t.Table.Tapped(event)
	if t.tracker.selectedRow == row && t.onDoubleClick != nil {
		t.onDoubleClick(row)
	}
}

func (t *resultTable) selectRow(row int) {
	t.tracker.selectRow(row)
}

func (t *resultTable) clearSelectedRow() {
	t.tracker.clearSelection()
}

// resultIndexForVisibleRow resolves a filtered table row back to the snapshot
// row. The bounds check prevents stale filter mappings from controlling a
// different point after a refresh.
func resultIndexForVisibleRow(visibleRow int, visibleRows []int, resultCount int) (int, bool) {
	if visibleRow < 0 || visibleRow >= len(visibleRows) {
		return 0, false
	}
	index := visibleRows[visibleRow]
	if index < 0 || index >= resultCount {
		return 0, false
	}
	return index, true
}
