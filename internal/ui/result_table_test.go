package ui

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
	desktopdriver "fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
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

func TestResultTableDoubleClickReportsSelectedVisibleRow(t *testing.T) {
	table := newHitTestResultTable(t)
	selected := -1
	table.onDoubleClick = func(row int) { selected = row }
	position := fyne.NewPos(10, 25)

	tapResultTableAt(table, position)
	tapResultTableAt(table, position)

	if selected != 0 {
		t.Fatalf("double-click selected visible row %d, want row 0", selected)
	}
}

func TestResultTableIgnoresHeaderAndBlankAreaDoubleClick(t *testing.T) {
	for _, tc := range []struct {
		name     string
		position fyne.Position
	}{
		{name: "header", position: fyne.NewPos(18, 4)},
		{name: "blank area", position: fyne.NewPos(18, 300)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := newResultTable(nil, nil, nil)
			opened := false
			table.onDoubleClick = func(int) { opened = true }
			event := &desktopdriver.MouseEvent{
				PointEvent: fyne.PointEvent{Position: tc.position},
				Button:     desktopdriver.MouseButtonPrimary,
			}

			// Neither location selects a data row, so the second mouse-down
			// must not reuse a previous row or open the point-control window.
			table.MouseDown(event)
			table.MouseDown(event)

			if opened {
				t.Fatalf("%s double-click opened a point", tc.name)
			}
		})
	}
}

func newHitTestResultTable(t *testing.T) *resultTable {
	t.Helper()
	app := test.NewApp()
	t.Cleanup(app.Quit)
	table := newResultTable(
		func() (int, int) { return 1, 1 },
		func() fyne.CanvasObject { return widget.NewLabel("point") },
		func(widget.TableCellID, fyne.CanvasObject) {},
	)
	table.ShowHeaderRow = true
	table.SetRowHeight(-1, 24)
	table.SetRowHeight(0, 24)
	table.OnSelected = func(id widget.TableCellID) { table.selectRow(id.Row) }
	table.OnUnselected = func(widget.TableCellID) { table.clearSelectedRow() }
	table.Resize(fyne.NewSize(240, 120))
	renderer := table.CreateRenderer()
	renderer.Layout(table.Size())
	return table
}

func tapResultTableAt(table *resultTable, position fyne.Position) {
	event := &desktopdriver.MouseEvent{
		PointEvent: fyne.PointEvent{Position: position},
		Button:     desktopdriver.MouseButtonPrimary,
	}
	table.MouseDown(event)
	table.Tapped(&fyne.PointEvent{Position: position})
}

func TestResultTableDoesNotOpenWhenSecondClickHitsHeaderOrBlankArea(t *testing.T) {
	for _, tc := range []struct {
		name string
		firstY  float32
		secondY float32
	}{
		{
			name: "header",
			firstY: 25, secondY: 23,
		},
		{
			name: "blank area",
			firstY: 47, secondY: 49,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := newHitTestResultTable(t)
			opened := false
			table.onDoubleClick = func(int) { opened = true }
			first := fyne.NewPos(10, tc.firstY)
			second := fyne.NewPos(10, tc.secondY)

			tapResultTableAt(table, first)
			tapResultTableAt(table, second)

			if opened {
				t.Fatalf("second click on %s opened the previously selected point", tc.name)
			}
		})
	}
}


func TestSecondaryClickInterruptsDoubleClickSequence(t *testing.T) {
	table := newHitTestResultTable(t)
	opened := false
	table.onDoubleClick = func(int) { opened = true }
	position := fyne.NewPos(10, 25)

	tapResultTableAt(table, position)
	table.MouseDown(&desktopdriver.MouseEvent{
		PointEvent: fyne.PointEvent{Position: position},
		Button:     desktopdriver.MouseButtonSecondary,
	})
	tapResultTableAt(table, position)

	if opened {
		t.Fatal("a primary click after a secondary click was treated as a double-click")
	}
}
