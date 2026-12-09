package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

// TestPressDraggingAGridCellDragsItsFileAndRunsNothing covers a grid cell: a press that moves drags the cell's file out
// and runs nothing. The pointer reaching the cell chooses it, as hovering does; the drag chooses no other cell.
func TestPressDraggingAGridCellDragsItsFileAndRunsNothing(t *testing.T) {
	const shot = "/Users/alice/Pictures/shot.png"
	set := fake.NewSet()
	app := &App{ports: set.Ports()}
	ran := &[]string{}
	cells := []search.Item{
		{Title: "a.txt"},
		{Title: "shot.png", DragPaths: pathsOf(shot), Actions: []search.Action{{Title: "Open", Run: func(search.Host) { *ran = append(*ran, "shot.png") }}}},
	}
	root := &palette.View{
		Title:  "Grid",
		Search: func(string) []search.Item { return cells },
		Grid: &palette.Grid{Columns: 2, CellHeight: 96, Cell: func(it search.Item) {
			ui.Text(it.Title)
		}},
	}
	pal := palette.New(palette.Options{Root: root, Clock: fake.NewClock(), Synchronous: true, DragRow: app.dragRow})
	pal.Attach(&dragWindow{})
	pal.Show()
	tt := ui.NewTester(pal.View, 720, 470)
	tt.Frame()

	x, y := centerOf(t, tt, "shot.png")
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 30, Y: y + 2})
	tt.Frame()
	tt.Release(ui.Point{X: x + 30, Y: y + 2})
	tt.Frame()

	calls := set.FileDrag.Calls()
	if len(calls) != 1 || len(calls[0].Paths) != 1 || calls[0].Paths[0] != shot {
		t.Fatalf("drag calls = %v, want one drag of %s", calls, shot)
	}
	if got := pal.Chosen(); got != 1 {
		t.Fatalf("after a drag of cell 1, cell %d is chosen, want the cell the pointer stood on", got)
	}
	if len(*ran) != 0 {
		t.Fatalf("a drag ran the cell: %v", *ran)
	}
}

// centerOf returns the middle of the element showing title, failing the test when none is on screen.
func centerOf(t *testing.T, tt *ui.Tester, title string) (float32, float32) {
	t.Helper()
	rect, ok := tt.Find(title)
	if !ok {
		t.Fatalf("%q is not on screen", title)
	}
	return rect.X + rect.W/2, rect.Y + rect.H/2
}

// TestAGridCellChoosesOnPointerMovementAndRunsOnClick checks 1.x's grid: the pointer moving onto a cell chooses it, and a
// click runs it.
func TestAGridCellChoosesOnPointerMovementAndRunsOnClick(t *testing.T) {
	set := fake.NewSet()
	app := &App{ports: set.Ports()}
	ran := &[]string{}
	cells := []search.Item{
		{Title: "a.txt", Actions: []search.Action{{Title: "Open", Run: func(search.Host) { *ran = append(*ran, "a.txt") }}}},
		{Title: "b.txt", Actions: []search.Action{{Title: "Open", Run: func(search.Host) { *ran = append(*ran, "b.txt") }}}},
	}
	root := &palette.View{
		Title:  "Grid",
		Search: func(string) []search.Item { return cells },
		Grid: &palette.Grid{Columns: 2, CellHeight: 96, Cell: func(it search.Item) {
			ui.Text(it.Title)
		}},
	}
	pal := palette.New(palette.Options{Root: root, Clock: fake.NewClock(), Synchronous: true, DragRow: app.dragRow})
	pal.Attach(&dragWindow{})
	pal.Show()
	tt := ui.NewTester(pal.View, 720, 470)
	tt.Frame()

	x, y := centerOf(t, tt, "b.txt")
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.MoveTo(ui.Point{X: x + 4, Y: y})
	tt.Frame()
	if got := pal.Chosen(); got != 1 {
		t.Fatalf("pointer moved onto cell 1: chosen = %d, want 1", got)
	}
	if len(*ran) != 0 {
		t.Fatalf("pointer movement ran a cell: %v", *ran)
	}
	if err := tt.Click("b.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(*ran) != 1 || (*ran)[0] != "b.txt" {
		t.Fatalf("a click did not run the cell: %v", *ran)
	}
}
