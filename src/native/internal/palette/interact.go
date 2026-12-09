package palette

import (
	"strings"

	"github.com/egoist/mygo/ui"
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
	el.OnPointerMove(func(_, _ float32) { p.pointAt(key) })
	el.OnClick(func() { p.clickRow(key) })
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
