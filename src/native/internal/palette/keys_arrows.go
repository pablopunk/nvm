package palette

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// onSearchKey sees the keys before the search field takes them. Enter and the vertical arrows act as they arrive, so
// keys pressed faster than frames are drawn keep their order. A grid takes ArrowLeft and ArrowRight for its cells. In a
// list, inside the query the field moves the caret, as in 1.x; at the start ArrowLeft closes an open menu or goes back
// a page, and at the end ArrowRight opens the menu of the chosen row.
func (p *Palette) onSearchKey(k ui.TextKey) bool {
	if isStripToggle(k.Mods, k.Key) {
		return p.toggleStrip()
	}
	if k.Mods != 0 {
		return false
	}
	if p.stripArrowKey(k.Key) {
		return true
	}
	switch k.Key {
	case ui.KeyEnter:
		p.onEnter()
		return true
	case ui.KeyDown, ui.KeyUp:
		return p.arrowOnArrival(k.Key)
	}
	start, _ := p.query.selection()
	switch {
	case p.gridTakesArrow(k.Key) && k.Key == ui.KeyLeft:
		p.choose(p.chosen - 1)
	case p.gridTakesArrow(k.Key):
		p.choose(p.chosen + 1)
	case k.Key == ui.KeyLeft && start == 0 && p.leftLeavesSearch():
		p.leaveSearchLeft()
	case k.Key == ui.KeyRight && start == utf8.RuneCountInString(p.queryText()) && p.rightOpensMenu():
		p.openActionMenu(0)
	default:
		return false
	}
	return true
}

// arrowOnArrival moves the choice for ArrowUp or ArrowDown as the key arrives. Rows that changed under the user since
// they were drawn take no arrow, unless the host replaced the query since then (a form leaving a field edit): Down,
// Down, Enter then still opens the row two below, in order.
func (p *Palette) arrowOnArrival(key ui.Key) bool {
	if !p.hostWroteQuery && !p.actionsOpen && !p.admitPresentedChoice() {
		return true
	}
	return p.stepWithArrow(key)
}

// stepWithArrow moves the choice for ArrowUp or ArrowDown as the key arrives. Enter acts as it arrives too, so keys
// pressed faster than frames are drawn keep their order and none is lost: Down then Enter runs the row below.
func (p *Palette) stepWithArrow(key ui.Key) bool {
	v := p.cur()
	if v.sideNow().Focused() || v.Body != nil {
		return false
	}
	delta := 1
	if key == ui.KeyUp {
		delta = -1
	}
	switch {
	case p.actionsOpen:
		p.moveMenuChoice(delta)
	case v.Grid != nil:
		p.choose(p.chosen + delta*max(v.Grid.Columns, 1))
	case p.stepRootHistory(delta < 0, delta > 0):
	default:
		p.choose(p.chosen + delta)
	}
	return true
}

// gridTakesArrow reports whether a grid takes ArrowLeft and ArrowRight from the field, as 1.x does: the cells move and
// the caret stays put. Without rows, or with the action menu open, the field keeps them.
func (p *Palette) gridTakesArrow(key ui.Key) bool {
	return (key == ui.KeyLeft || key == ui.KeyRight) && p.cur().Grid != nil && !p.actionsOpen && len(p.results) > 0
}

// leftLeavesSearch reports whether ArrowLeft at the start of the query does something: it closes the open menu, or goes
// back from a page.
func (p *Palette) leftLeavesSearch() bool {
	return p.actionsOpen || (len(p.stack) > 1 && p.listsRows())
}

// leaveSearchLeft is ArrowLeft at the start of the query: it closes the open menu, or goes back a page.
func (p *Palette) leaveSearchLeft() {
	if p.actionsOpen {
		p.closeActionMenu()
		return
	}
	p.Pop()
}

// rightOpensMenu reports whether ArrowRight at the end of the query opens the menu of the chosen row.
func (p *Palette) rightOpensMenu() bool {
	return !p.actionsOpen && p.listsRows() && len(p.menuActions()) > 0
}

// listsRows reports whether the arrows act on the view's rows: a grid moves with them, and a body draws its own keys.
func (p *Palette) listsRows() bool {
	v := p.cur()
	return v.Grid == nil && v.Body == nil
}
