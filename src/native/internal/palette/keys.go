package palette

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/search"
)

// onKey takes the keys the focused element left, at the palette's root. It routes them to the side while the side has
// the focus, and to the page on top otherwise, and reports whether one of them used the key.
func (p *Palette) onKey(k ui.KeyEvent) bool {
	defer p.touch()
	if side := p.cur().sideNow(); side.Focused() && side.shell != nil {
		return side.onKey(k)
	}
	return p.routeKey(p.cur(), k)
}

// routeKey routes a key for the view on top, in the order the contract fixes: the action menu first, then the view's
// own keys, then the menu's toggle and Tab, then Escape, then Backspace, then the list, and the shortcuts of the
// actions. Command-K never strands focus: it toggles the menu, and the menu closes on Escape or Command-K.
func (p *Palette) routeKey(v *View, k ui.KeyEvent) bool {
	if p.actionsOpen {
		return p.menuKey(k)
	}
	if p.wantFocus && p.menuInput != nil && p.menuInput.Focused() {
		return true
	}
	if v.OnKey != nil && v.OnKey(p, k) {
		return true
	}
	switch {
	case is(k, Mod, ui.KeyK) && (p.strip.focused || len(p.menuActions()) > 0):
		p.openActionMenu(0)
	case is(k, 0, ui.KeyTab) && p.tabAsksAI():
		p.rememberQuery(p.queryText())
		p.push(p.opts.AskAI(strings.TrimSpace(p.queryText()), p.queryTypedByHuman()))
	case is(k, 0, ui.KeyEscape):
		p.escape(v)
	case is(k, 0, ui.KeyBackspace) && p.backspaceLeaves(v):
		p.Pop()
	case isStripToggle(k.Mods, k.Key) && p.toggleStrip():
	case k.Mods == 0 && p.stripArrowKey(k.Key):
	case v.Body == nil && p.navigateRows(v, k):
	default:
		return p.runActionShortcut(k)
	}
	return true
}

// is reports whether k is key pressed with exactly mods, as a shortcut names it.
func is(k ui.KeyEvent, mods ui.Modifiers, key ui.Key) bool {
	return k.Mods == mods && k.Key == key
}

// tabAsksAI reports whether Tab opens the AI chat for the query: at the root, with text in the field.
func (p *Palette) tabAsksAI() bool {
	return len(p.stack) == 1 && p.opts.AskAI != nil && strings.TrimSpace(p.queryText()) != ""
}

// backspaceLeaves reports whether Backspace goes back a page: an empty query on a pushed page that shows its field.
func (p *Palette) backspaceLeaves(v *View) bool {
	return p.queryText() == "" && (len(p.stack) > 1 || p.entryBoundary > 0) && !v.HideInput && v.Body == nil
}

// menuKey routes a key while the action menu is open: it closes on Escape or Command-K, moves with the arrows, keeps
// Tab, and runs the shortcuts of the actions it lists.
func (p *Palette) menuKey(k ui.KeyEvent) bool {
	switch {
	case is(k, 0, ui.KeyEscape) || is(k, Mod, ui.KeyK):
		p.closeActionMenu()
	case is(k, 0, ui.KeyDown):
		p.moveMenuChoice(1)
	case is(k, 0, ui.KeyUp):
		p.moveMenuChoice(-1)
	case is(k, 0, ui.KeyTab):
	default:
		return p.runActionShortcut(k)
	}
	return true
}

// navigateRows moves the cursor of a list or grid by the arrows, or walks the root's query history, and reports whether
// it used the key.
func (p *Palette) navigateRows(v *View, k ui.KeyEvent) bool {
	if v.Grid != nil {
		return p.moveGridChoice(v.Grid, k)
	}
	down, up := is(k, 0, ui.KeyDown), is(k, 0, ui.KeyUp)
	if !down && !up {
		return false
	}
	if p.stepRootHistory(up, down) {
		return true
	}
	if down {
		p.choose(p.chosen + 1)
	} else {
		p.choose(p.chosen - 1)
	}
	return true
}

// runActionShortcut runs the first action whose key k is: the chosen row's, then the page's own, as a row's shortcut
// does. It reports whether one ran.
func (p *Palette) runActionShortcut(k ui.KeyEvent) bool {
	if k.Key == 0 {
		return false
	}
	if p.strip.focused && p.actionsOpen {
		return p.stripShortcut(k)
	}
	if p.strip.focused {
		return p.stripShortcut(k) || p.runPageShortcut(k)
	}
	before := p.chosen
	if !p.admitPresentedChoice() {
		return p.runPageShortcut(k)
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
		if a.Key != 0 && is(k, a.Mods, a.Key) {
			if p.actionsOpen {
				p.closeActionMenu()
			}
			if rowAction && i < rowActions {
				p.runRowAction(key, a)
			} else {
				p.runAction(a)
			}
			return true
		}
	}
	return false
}

// runPageShortcut runs the page's own action whose key k is, where no row's choice is admitted.
func (p *Palette) runPageShortcut(k ui.KeyEvent) bool {
	v := p.cur()
	if v.Actions == nil {
		return false
	}
	for _, action := range v.Actions() {
		if action.Key != 0 && is(k, action.Mods, action.Key) {
			if p.actionsOpen {
				p.closeActionMenu()
			}
			p.runAction(action)
			return true
		}
	}
	return false
}

// escape is the palette's Escape, as 1.x reads it: the root's history walk ends, then the page may use the key, then a
// pushed page is left, and at the root the palette hides, whatever the query holds.
func (p *Palette) escape(v *View) {
	switch {
	case p.restoreRootDraft():
	case p.stripEscape():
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
