package palette

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/search"
)

// keys routes the keyboard for the view on top, in the order the contract fixes: the action menu first, then the
// view's own keys, then the menu's toggle and Tab, then Escape, then Backspace, then the list, and the shortcuts of the
// actions. Command-K never strands focus: it toggles the menu, and the menu closes on Escape or Command-K.
func (p *Palette) keys(v *View) {
	c := ui.Current()
	if side := v.sideNow(); side.Focused() {
		side.keys()
		return
	}
	if edge := p.takeSearchEdge(); edge != edgeNone {
		p.runSearchEdge(edge)
		return
	}
	if p.actionsOpen {
		// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
		switch {
		case p.menuCloseShortcut():
			p.closeActionMenu()
		case c.Shortcut(0, ui.KeyDown):
			p.moveMenuChoice(1)
		case c.Shortcut(0, ui.KeyUp):
			p.moveMenuChoice(-1)
		case c.Shortcut(0, ui.KeyTab):
		default:
			p.runActionShortcut()
		}
		return
	}
	if v.OnKey != nil && v.OnKey(p) {
		return
	}
	if c.Shortcut(Mod, ui.KeyK) && len(p.menuActions()) > 0 {
		p.openActionMenu(0)
		return
	}
	if len(p.stack) == 1 && p.opts.AskAI != nil && strings.TrimSpace(p.queryText()) != "" && c.Shortcut(0, ui.KeyTab) {
		p.rememberQuery(p.queryText())
		p.push(p.opts.AskAI(strings.TrimSpace(p.queryText()), p.queryTypedByHuman()))
		return
	}
	// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
	// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(0, ui.KeyEscape) {
		p.escape(v)
		return
	}
	if p.queryText() == "" && (len(p.stack) > 1 || p.entryBoundary > 0) && !v.HideInput && v.Body == nil && c.Shortcut(0, ui.KeyBackspace) {
		p.Pop()
		return
	}
	if v.Body == nil && p.navigateRows(v) {
		return
	}
	p.runActionShortcut()
}

// navigateRows moves the cursor of a list or grid by the arrows. It reports whether the root's query history took the
// keys, which ends the keys of the frame.
func (p *Palette) navigateRows(v *View) bool {
	c := ui.Current()
	if v.Grid != nil {
		p.moveGridChoice(v.Grid)
		return false
	}
	if p.searchFocused && p.searchFocusedLast {
		// The field, focused for a frame already, hands the arrows to onSearchKey as they arrive, in order with Enter. A shortcut for them
		// would claim them, and they would wait for the next frame behind an Enter that acts at once.
		return false
	}
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	down, up := c.Shortcut(0, ui.KeyDown), c.Shortcut(0, ui.KeyUp)
	if p.stepRootHistory(up, down) {
		return true
	}
	if down {
		p.choose(p.chosen + 1)
	}
	if up {
		p.choose(p.chosen - 1)
	}
	return false
}

// runActionShortcut runs the first action whose key was pressed: the chosen row's, then the page's own, as a row's
// shortcut does.
func (p *Palette) runActionShortcut() {
	c := ui.Current()
	before := p.chosen
	admitted := p.admitPresentedChoice()
	if !admitted {
		if v := p.cur(); v.Actions != nil {
			for _, action := range v.Actions() {
				// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
				if action.Key != 0 && c.Shortcut(action.Mods, action.Key) {
					if p.actionsOpen {
						p.closeActionMenu()
					}
					p.runAction(action)
					return
				}
			}
		}
		return
	}
	defer func() {
		if !p.choicePinned {
			p.chosen = before
		}
	}()
	key, rowAction := p.chosenRowKey()
	actions := p.shortcutActions()
	rowActions := 0
	if it := p.actionableItem(); it != nil {
		row := it.Actions
		if p.usesPresentedActions() {
			key, row = p.presented.learnKey, p.presented.actions
		}
		if p.actionsOpen && p.menuSource != nil {
			row = p.menuSource
		}
		rowActions = len(row)
		actions = append([]search.Action(nil), row...)
		if v := p.cur(); v.Actions != nil {
			actions = append(actions, v.Actions()...)
		}
	}
	for i, a := range actions {
		if a.Key != 0 && c.Shortcut(a.Mods, a.Key) {
			if p.actionsOpen {
				p.closeActionMenu()
			}
			if rowAction && i < rowActions {
				p.runRowAction(key, a)
			} else {
				p.runAction(a)
			}
			return
		}
	}
}

// escape is the palette's Escape, as 1.x reads it: the root's history walk ends, then the page may use the key, then a
// pushed page is left, and at the root the palette hides, whatever the query holds.
func (p *Palette) escape(v *View) {
	switch {
	case p.restoreRootDraft():
	case v.OnEscape != nil && v.OnEscape():
	case len(p.stack) > 1:
		if p.entryBoundary > 0 && len(p.stack) == p.entryBoundary+1 {
			p.Hide()
		} else {
			p.Pop()
		}
	default:
		p.Hide()
	}
}

// menuCloseShortcut is Escape or Command-K for the open menu while its search field does not hold the keyboard. While
// the field holds it, no shortcut is registered for them: a registered shortcut claims the key, so the field's
// OnTextKey (menuTextKey) never sees it and the menu closes only in the next frame, after a key typed right behind it
// has already gone into the closing menu's field and been lost with it.
func (p *Palette) menuCloseShortcut() bool {
	c := ui.Current()
	if p.menuInput.Focused() {
		return false
	}
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	return c.Shortcut(0, ui.KeyEscape) || c.Shortcut(Mod, ui.KeyK)
}
