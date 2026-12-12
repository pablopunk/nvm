package palette

import "github.com/egoist/mygo/ui"

// focusInput gives the keyboard to the text input of the page on top: the input the page draws itself when it owns
// one, otherwise the search field. A view that hides its field hands the keyboard to its list. An element the next
// frame makes takes it then (applyFocus).
func (p *Palette) focusInput() {
	p.requestInputFocus()
	p.applyFocus()
	p.touch()
}

func (p *Palette) requestInputFocus() {
	p.cur().sideNow().unfocus()
	v := p.cur()
	p.focusList = v.Input == nil && v.HideInput && v.Body == nil
	p.wantFocus = true
}

// applyFocus gives the keyboard to the element focusInput asked for, once it is made.
func (p *Palette) applyFocus() {
	if !p.wantFocus {
		return
	}
	if el, ok := p.focusTarget(); ok {
		el.Focus()
		p.wantFocus = el == p.root && p.focusList
	}
}

// focusTarget is the element of the page on top that takes the keyboard, and false while it is not made yet. A page
// with nothing to type in or move through holds the keys at the palette's root, so its keys still reach the palette.
func (p *Palette) focusTarget() (ui.Element, bool) {
	v := p.cur()
	if v.Input != nil {
		return *v.Input, v.Input.Valid()
	}
	if p.focusList && p.listView == v && p.list != nil && p.list.Valid() {
		return p.list.Element, true
	}
	if !p.focusList && p.searchView == v && p.query.input != nil && p.query.input.Valid() {
		return p.query.input.Element, true
	}
	if v.HideInput && p.root.Valid() {
		return p.root, true
	}
	return ui.Element{}, false
}

// ownsKeyboard reports whether a page this palette makes takes the keyboard: the window's palette unless its side has
// it, a side's palette while the side has it.
func (p *Palette) ownsKeyboard() bool {
	if p.side != nil {
		return p.side.focused
	}
	return !p.cur().sideNow().Focused()
}

// revealRow scrolls the list as little as shows its row, above the footer that floats over the list's bottom padding.
func (p *Palette) revealRow(row int) {
	switch {
	case p.cur().Grid != nil && p.grid != nil && p.grid.Valid():
		p.grid.ScrollTo(row, 0)
	case p.list != nil && p.list.Valid():
		p.list.ScrollTo(row, 0)
	}
}
