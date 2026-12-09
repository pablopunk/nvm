package palette

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// interactionState is what the rows and cells remember between frames: where the pointer was, whether a press is
// under way, and whether a click already ran a result in the frame being built.
type interactionState struct {
	pointer          pointerAt
	pressing         bool
	pressingNow      bool
	clickedThisFrame bool
}

// pointerAt is where the pointer was last seen over a row or cell, in the window's DIPs.
type pointerAt struct {
	x, y  float32
	known bool
}

// listRow draws result i as a list row. Pointer movement chooses it and a click chooses and runs it, as 1.x's cmdk
// items do. A row that drags out files draws through the host's drag element, which is its click target.
func (p *Palette) listRow(i int, draw func()) {
	it := p.results[i]
	if it.Disabled {
		draw()
		return
	}
	el := p.rowElement(it, draw)
	p.hoverChoose(el, i)
	p.clickRun(el, i)
}

// rowElement draws a row inside the element that takes its pointer and click: the host's drag element when the row
// drags files, else a plain column.
func (p *Palette) rowElement(it search.Item, draw func()) ui.Element {
	if src, ok := p.dragSourceOf(it); ok {
		return p.opts.DragRow(src, draw)
	}
	el := ui.Column()
	el.Children(draw)
	return el
}

// cellContent draws what a grid cell shows and returns the element that takes its click. A cell that drags files
// draws through the host's drag element, which is the click target; any other cell is clicked through the cell.
func (p *Palette) cellContent(g *Grid, cell ui.Element, i int) ui.Element {
	it := p.results[i]
	if src, ok := p.dragSourceOf(it); ok {
		return p.opts.DragRow(src, func() { g.Cell(it) })
	}
	g.Cell(it)
	return cell
}

// hoverChoose chooses result i when the pointer itself moved over it, as 1.x does. A list that scrolls under a still
// pointer chooses nothing, so keyboard movement is not undone. A press that is dragging chooses nothing either.
func (p *Palette) hoverChoose(el ui.Element, i int) {
	if p.actionsOpen {
		return
	}
	p.notePress(el)
	// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
	x, y, over := el.PointerPosition()
	if !over {
		return
	}
	b := el.Bounds()
	at := pointerAt{x: b.X + x, y: b.Y + y, known: true}
	moved := p.interact.pointer.known && (at.x != p.interact.pointer.x || at.y != p.interact.pointer.y)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if moved && !p.interact.pressing && !el.Pressed() {
		p.choosePointed(i)
	}
	p.interact.pointer = at
}

// notePress records that el is pressed in this frame, so the next frame's pointer moves choose nothing.
func (p *Palette) notePress(el ui.Element) {
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if el.Pressed() {
		p.interact.pressingNow = true
	}
}

// clickRun chooses result i and runs it when a click lands on its element. A press that moves past the drag threshold
// is no click, so a drag neither chooses nor runs.
func (p *Palette) clickRun(el ui.Element, i int) {
	if p.actionsOpen {
		return
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if !el.Clicked() {
		return
	}
	p.interact.clickedThisFrame = true
	p.choose(i)
	p.runDefault()
}
