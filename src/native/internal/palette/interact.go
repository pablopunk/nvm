package palette

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// interactiveRow draws a row inside the element that takes its pointer and click: the host's drag element when the row
// drags files, else a plain column. The pointer moving over it chooses it, as 1.x's cmdk items do; a list that scrolls
// under a still pointer chooses nothing, so keyboard movement is not undone. A click chooses it and runs it.
func (p *Palette) interactiveRow(it listItem, draw func()) {
	var el ui.Element
	if it.drag != "" && p.opts.DragRow != nil {
		el = p.opts.DragRow(DragSource{Paths: strings.Split(it.drag, "\x00"), Image: it.dragImage}, draw)
	} else {
		el = ui.Column().Children(draw)
	}
	p.chooseOnPointer(el, it.key)
}

// chooseOnPointer has the pointer moving over el choose the result of key, and a click on el choose and run it. A
// press that moves past the drag threshold is no click, so a drag neither chooses nor runs.
func (p *Palette) chooseOnPointer(el ui.Element, key string) {
	p.chooseOnPointerMotion(el, key)
	el.OnClick(func() { p.clickRow(key) })
	p.openMenuOnSecondaryPress(el, key)
}

// openMenuOnSecondaryPress has a right-click on el choose the result of key and open its action menu, as Command-K does.
func (p *Palette) openMenuOnSecondaryPress(el ui.Element, key string) {
	design.OnSecondaryPress(el, func() { p.openRowMenu(key) })
}

// openRowMenu chooses the result of key and opens its action menu in place of any menu already open.
func (p *Palette) openRowMenu(key string) {
	i := p.rowIndex(key)
	if i < 0 {
		return
	}
	if p.actionsOpen {
		p.resetActionMenu()
	}
	p.leaveStrip()
	p.choose(i)
	if len(p.menuActions()) > 0 {
		p.openActionMenu(0)
	}
	p.touch()
}

// chooseOnPointerMotion has the pointer moving over el choose the result of key. MyGo also reports a move to the
// element under a still pointer as a modifier key goes down or up, as Ctrl does for Ctrl+Enter: only a pointer that
// changed its place in the window chooses, so the keys never move the choice to the row the pointer rests on.
func (p *Palette) chooseOnPointerMotion(el ui.Element, key string) {
	el.OnPointerMove(func(x, y float32) {
		if p.pointerMovedTo(el, x, y) {
			p.pointAt(key)
		}
	})
}

// pointerMovedTo records where the pointer is in the window, given its place in el, and reports whether it moved
// since it was last seen over a row or a cell.
func (p *Palette) pointerMovedTo(el ui.Element, x, y float32) bool {
	b := el.Bounds()
	at := ui.Point{X: b.X + x, Y: b.Y + y}
	moved := p.pointerSeen && at != p.pointerAt
	p.pointerAt, p.pointerSeen = at, true
	return moved
}

// pointAt chooses the result of key for the pointer, unless the action menu is open over the rows.
func (p *Palette) pointAt(key string) {
	if p.actionsOpen {
		return
	}
	if i := p.rowIndex(key); i >= 0 && i != p.chosen {
		p.choosePointed(i)
		p.touch()
	}
}

// clickRow chooses the result of key and runs it, unless the action menu is open over the rows.
func (p *Palette) clickRow(key string) {
	if p.actionsOpen {
		return
	}
	if i := p.rowIndex(key); i >= 0 {
		p.choose(i)
		p.runDefault()
	}
	p.touch()
}
