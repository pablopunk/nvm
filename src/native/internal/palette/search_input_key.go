package palette

import (
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/logx"
)

// onSearchInputKey routes empty-query Backspace before the focused text input consumes it. Other search keys retain
// their existing edge and Enter handling.
func (p *Palette) onSearchInputKey(k ui.TextKey) bool {
	defer p.touch()
	if k.Key == ui.KeyEnter {
		diag.ActionTrace("input-enter", logx.F{"menu_open": p.actionsOpen})
	}
	if k.Mods != 0 && !p.actionsOpen && p.stripShortcut(ui.KeyEvent{Mods: k.Mods, Key: k.Key}) {
		return true
	}
	v := p.cur()
	if k.Mods == 0 && k.Key == ui.KeyBackspace && k.Text() == "" && !p.actionsOpen &&
		len(p.stack) > 1 && !v.HideInput && v.Body == nil {
		p.Pop()
		return true
	}
	return p.onSearchKey(k)
}

// onSearchChange follows an edit of the user's in the search field: the history walk ends and the rows follow the text.
func (p *Palette) onSearchChange() {
	p.query.noteFieldState()
	p.resetRootHistory()
	p.resetStrip()
	p.search()
	p.touch()
}

// onSearchSubmit is Enter in the search field when its key handler left it.
func (p *Palette) onSearchSubmit() {
	p.onEnter()
	p.touch()
}
