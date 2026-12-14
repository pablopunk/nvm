package palette

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// gridPageRows is how many grid rows Page Up and Page Down move the choice by.
const gridPageRows = 5

// gridCellRadius is the corner radius of a cell's plate.
const gridCellRadius = 8

// gridLoadingCells is how many placeholder cells follow the results while a second batch is arriving. They sit in the
// slots after the last result, so the results never move when the batch lands.
const gridLoadingCells = 3

// gridLine is one row of a grid's cells as the list shows it: the row, the generation of the results it shows and
// how many slots the grid has. A line is made again when the results change, not when the cursor moves.
type gridLine struct {
	row   int
	gen   uint64
	slots int
}

func gridLineKey(l gridLine) string { return strconv.Itoa(l.row) }

// gridBody draws the rows of a grid view as cells, Columns to a row. The list builds only the rows on screen, so a
// grid of thousands of rows costs what its visible rows cost.
func (p *Palette) gridBody(v *View, g *Grid) {
	c := ui.Current()
	p.followChoice()
	cols := max(g.Columns, 1)
	lines := ui.NewMemoFunc(func() []gridLine { p.revision(); return p.gridLines(cols) }, gridLinesEqual)
	container := ui.Row().Style(s.Grow(1), s.MinHeight(0))
	width := container.Size()
	windowSize := c.Size()
	cellHeight := func() float32 {
		w := width.Get().Width
		if w <= 0 {
			w = windowSize.Get().Width
		}
		if g.ImageAspectRatio > 0 && w > 0 {
			return mediaGridCellHeight(w, cols, g.ImageAspectRatio)
		}
		return g.CellHeight
	}
	container.Children(func() {
		grid := ui.List(lines, gridLineKey, func(l gridLine, _ ui.ListRow) { p.gridRow(g, l, cellHeight) }).
			Style(s.Grow(1), s.Height(s.Fill), s.Padding(p.listPadding(6, 6))).Label(viewTitle(v))
		grid.KeepFocus()
		p.grid, p.listView = grid, v
		p.revealChoiceAsItMovesOrResizes(grid.Element)
	})
}

// gridLines are the rows of the grid now: one per Columns slots.
func (p *Palette) gridLines(cols int) []gridLine {
	slots := p.gridSlots(p.pendingBatch())
	lines := make([]gridLine, (slots+cols-1)/cols)
	for i := range lines {
		lines[i] = gridLine{row: i, gen: p.resultsGen, slots: slots}
	}
	return lines
}

func gridLinesEqual(a, b []gridLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// gridSlots is how many cells the grid lays out: one per result, and the loading placeholders while a batch arrives.
func (p *Palette) gridSlots(loading bool) int {
	if loading {
		return len(p.results) + gridLoadingCells
	}
	return len(p.results)
}

// gridRow draws one row of cells. Every row has Columns slots, so the cells of a short last row keep the columns
// of the rows above; the slots past the last result are placeholders while a batch arrives, and empty otherwise.
func (p *Palette) gridRow(g *Grid, l gridLine, cellHeight func() float32) {
	cols := max(g.Columns, 1)
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(4, 8)).Children(func() {
		for i := l.row * cols; i < (l.row+1)*cols; i++ {
			switch {
			case i < len(p.results):
				p.gridCell(g, i, cellHeight)
			case i < l.slots:
				ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(cellHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() { design.LoadingCell(g.Compact) })
			default:
				ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(cellHeight))
			}
		}
	})
}

// gridCell draws result i as a cell: the plate of the cursor, the content Grid.Cell draws, and the row's title as the
// cell's label for assistive technology. The pointer moving over it chooses it, and a click chooses and runs it.
func (p *Palette) gridCell(g *Grid, i int, cellHeight func() float32) {
	k := design.Tokens()
	it := p.results[i]
	key := p.resultKeys()[i]
	plate := func() s.Color {
		if p.isChosen(key) {
			return k.AccentMuted
		}
		return s.Transparent
	}
	cell := ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(cellHeight), s.Radius(gridCellRadius), s.Overflow(s.Clip), s.Padding(8), s.Align(s.Center), s.Justify(s.Center), s.Background(plate)).Label(it.Title)
	src, drags := p.dragSourceOf(it)
	if !drags {
		cell.Children(func() { g.Cell(it) })
		p.chooseOnPointer(cell, key)
		return
	}
	p.chooseOnPointerMotion(cell, key)
	p.openMenuOnSecondaryPress(cell, key)
	cell.Children(func() {
		p.opts.DragRow(src, func() { g.Cell(it) }).OnClick(func() { p.clickRow(key) })
	})
}

// moveGridChoice moves the choice across the cells with the arrows, to the first or last cell with Home and End, and
// by a page of rows with Page Up and Page Down. It reports whether it used the key.
func (p *Palette) moveGridChoice(g *Grid, k ui.KeyEvent) bool {
	cols := max(g.Columns, 1)
	page := gridPageRows * cols
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyRight:
		p.choose(p.chosen + 1)
	case ui.KeyLeft:
		p.choose(p.chosen - 1)
	case ui.KeyDown:
		p.choose(p.chosen + cols)
	case ui.KeyUp:
		p.choose(p.chosen - cols)
	case ui.KeyPageDown:
		p.choose(p.chosen + page)
	case ui.KeyPageUp:
		p.choose(p.chosen - page)
	case ui.KeyHome:
		p.choose(0)
	case ui.KeyEnd:
		p.choose(len(p.results) - 1)
	default:
		return false
	}
	return true
}

// mediaGridCellHeight reserves the image and both text lines using the measured grid pane width.
func mediaGridCellHeight(width float32, columns int, ratio float32) float32 {
	cols := max(columns, 1)
	// List and row horizontal padding, column gaps, and cell padding.
	imageWidth := max((width-28-float32(cols-1)*8)/float32(cols)-16, 1)
	return imageWidth/ratio + 58
}
