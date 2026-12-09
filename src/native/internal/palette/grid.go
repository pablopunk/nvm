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

// gridBody draws the rows of a grid view as cells, Columns to a row. The list builds only the rows on screen,
// so a grid of thousands of rows costs what its visible rows cost.
func (p *Palette) gridBody(g *Grid) {
	c := ui.Current()
	if it := p.chosenItem(); it != nil {
		p.announceSelection(it)
	}
	p.list.Selected, p.list.Selection, p.list.Key, p.list.Label = nil, nil, gridRowKey, nil
	cols := max(g.Columns, 1)
	slots := p.gridSlots(p.pendingBatch())
	rows := (slots + cols - 1) / cols
	container := ui.Row().Style(s.Grow(1), s.MinHeight(0))
	container.Children(func() {
		measured := *g
		width := container.Bounds().W
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		windowWidth, _ := c.Size()
		if windowWidth != p.gridWindowWidth || width != p.gridPaneWidth {
			p.gridWindowWidth, p.gridPaneWidth = windowWidth, width
			// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
			c.Invalidate()
		}
		if width <= 0 {
			width = c.Root().Bounds().W
		}
		if g.ImageAspectRatio > 0 && width > 0 {
			measured.CellHeight = mediaGridCellHeight(width, cols, g.ImageAspectRatio)
		}
		g = &measured
		quiet := *c.Theme()
		quiet.Background = s.Transparent
		quiet.SurfaceHover = s.Transparent // the cursor plate is the only highlight; a hover plate would be a second one
		quiet.Accent, quiet.AccentHover, quiet.AccentPressed = s.Transparent, s.Transparent, s.Transparent
		// TODO(mygo 1.0): ui.Themed takes a signal in 1.0, not a pointer: keep quiet in a *ui.Signal and pass it
		ui.Themed(&quiet).Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			// TODO(mygo 1.0): .Padding(6 + p.footerOverlayClearance()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			list := ui.List(&p.list, rows, func(r int) { p.gridRow(g, r, slots) }).Style(s.Grow(1), s.Height(s.Fill), s.Padding(6, 6, 6+p.footerOverlayClearance(), 6))
			p.prepareFooterReveal(list, p.cur())
		})
	})
	if p.chosen < 0 && len(p.results) > 0 {
		p.chosen = 0
	}
}

// gridRowKey identifies a grid row. The key is a string: the automation tree reads keys as text, as the list's
// rows keys are.
func gridRowKey(row int) any {
	return strconv.Itoa(row)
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
func (p *Palette) gridRow(g *Grid, row, slots int) {
	cols := max(g.Columns, 1)
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(4, 8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := row * cols; i < (row+1)*cols; i++ {
			switch {
			case i < len(p.results):
				p.gridCell(g, i)
			case i < slots:
				p.gridLoadingCell(g)
			default:
				// TODO(mygo 1.0): .Height(g.CellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(g.CellHeight))
			}
		}
	})
}

// gridLoadingCell draws a placeholder cell. It has no label, plate or click: the choice never reaches it.
func (p *Palette) gridLoadingCell(g *Grid) {
	// TODO(mygo 1.0): .Height(g.CellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(g.CellHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() { design.LoadingCell(g.Compact) })
}

// gridCell draws result i as a cell: the plate of the cursor or the pointer, the content Grid.Cell draws, and
// the row's title as the cell's label for assistive technology. A click chooses the cell, a double click runs it.
func (p *Palette) gridCell(g *Grid, i int) {
	k := design.Tokens()
	it := p.results[i]
	// TODO(mygo 1.0): .Height(g.CellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	cell := ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(g.CellHeight), s.Radius(gridCellRadius), s.Overflow(s.Clip), s.Padding(8), s.Align(s.Center), s.Justify(s.Center)).Label(it.Title)
	if i == p.chosen {
		p.revealFooterRow(cell)
	}
	if i == p.chosen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		cell.Background(k.AccentMuted)
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		cell.Background(s.Transparent)
	}
	clickTarget := cell
	cell.Children(func() { clickTarget = p.cellContent(g, cell, i) })
	p.notePress(clickTarget)
	p.hoverChoose(cell, i)
	p.clickRun(clickTarget, i)
}

// moveGridChoice moves the choice across the cells with the arrows, to the first or last cell with Home and
// End, and by a page of rows with Page Up and Page Down.
func (p *Palette) moveGridChoice(g *Grid) {
	c := ui.Current()
	cols := max(g.Columns, 1)
	page := gridPageRows * cols
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	switch {
	case c.Shortcut(0, ui.KeyRight):
		p.choose(p.chosen + 1)
	case c.Shortcut(0, ui.KeyLeft):
		p.choose(p.chosen - 1)
	case c.Shortcut(0, ui.KeyDown):
		p.choose(p.chosen + cols)
	case c.Shortcut(0, ui.KeyUp):
		p.choose(p.chosen - cols)
	case c.Shortcut(0, ui.KeyPageDown):
		p.choose(p.chosen + page)
	case c.Shortcut(0, ui.KeyPageUp):
		p.choose(p.chosen - page)
	case c.Shortcut(0, ui.KeyHome):
		p.choose(0)
	case c.Shortcut(0, ui.KeyEnd):
		p.choose(len(p.results) - 1)
	}
}

// mediaGridCellHeight reserves the image and both text lines using the measured grid pane width.
func mediaGridCellHeight(width float32, columns int, ratio float32) float32 {
	cols := max(columns, 1)
	// List and row horizontal padding, column gaps, and cell padding.
	imageWidth := max((width-28-float32(cols-1)*8)/float32(cols)-16, 1)
	return imageWidth/ratio + 58
}
