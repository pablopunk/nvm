package palette

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/search"
)

// actions returns the actions of the chosen row, or of the page on top when it is a Body page with a menu, or nil.
func (p *Palette) actions() []search.Action {
	if p.strip.focused {
		card, _ := p.focusedCard()
		return card.menuActions()
	}
	if it := p.actionableItem(); it != nil {
		return it.Actions
	}
	if v := p.cur(); v.Actions != nil {
		return v.Actions()
	}
	return nil
}

// menuActions are the actions the action menu lists: all of actions() but those marked MenuHidden, whose shortcuts still
// run through actions().
func (p *Palette) menuActions() []search.Action {
	return menuActionsFrom(p.actions())
}

func menuActionsFrom(all []search.Action) []search.Action {
	visible := make([]search.Action, 0, len(all))
	seen := make(map[string]bool)
	for _, a := range all {
		if !a.MenuHidden {
			if a.Label != "" {
				if seen[a.Label] {
					a.Label = ""
				} else {
					seen[a.Label] = true
				}
			}
			visible = append(visible, a)
		}
	}
	return visible
}

// shortcutActions are the actions whose keys run now: the chosen row's, then the page on top's own.
func (p *Palette) shortcutActions() []search.Action {
	var out []search.Action
	if p.strip.focused {
		card, _ := p.focusedCard()
		out = append(out, card.menuActions()...)
	} else if it := p.actionableItem(); it != nil {
		out = append(out, it.Actions...)
	}
	if v := p.cur(); v.Actions != nil {
		out = append(out, v.Actions()...)
	}
	return out
}

// chosenItem returns the chosen row, or nil on a Body view and without rows.
func (p *Palette) chosenItem() *search.Item {
	if p.cur().Body != nil || p.chosen < 0 || p.chosen >= len(p.results) {
		return nil
	}
	return &p.results[p.chosen]
}

// actionableItem excludes retained rows belonging to a previous query or view.
func (p *Palette) actionableItem() *search.Item {
	if p.shownView != p.cur() || p.shownQuery != strings.TrimSpace(p.queryText()) {
		return nil
	}
	return p.chosenItem()
}

// recordPresentedChoice records what was drawn, not a later provider update.
func (p *Palette) recordPresentedChoice() {
	p.presented = presentedChoice{}
	if p.shownView != p.cur() || p.shownQuery != strings.TrimSpace(p.queryText()) {
		return
	}
	p.presented = presentedChoice{view: p.cur(), query: p.shownQuery, shows: p.shows, version: p.rowsVersion}
	p.choiceLost = false
	if p.choicePinned {
		p.choiceVersion = p.rowsVersion
	}
	if item := p.chosenItem(); item != nil {
		action, hasAction := item.DefaultAction()
		p.presented = presentedChoice{view: p.cur(), row: true, query: p.shownQuery, id: item.ID, kind: item.Kind, title: item.Title, provider: item.Provider, source: item.Source, publication: item.Publication, version: p.rowsVersion, shows: p.shows, chosen: p.chosen, action: action, actions: append([]search.Action(nil), item.Actions...), hasAction: hasAction, learnKey: item.LearnKey}
	}
}

func (p *Palette) usesPresentedActions() bool {
	shown := p.presented
	return shown.row && shown.view == p.cur() && shown.query == strings.TrimSpace(p.queryText()) && shown.shows == p.shows &&
		(!p.choicePinned || shown.version == p.rowsVersion && shown.chosen == p.chosen || p.pinnedChoiceIsTheDrawnRow())
}

// pinnedChoiceIsTheDrawnRow reports whether the row the user chose is the row last drawn chosen, still live and
// actionable, so a key runs what was drawn across a resend, as it does for a row the user did not move to.
func (p *Palette) pinnedChoiceIsTheDrawnRow() bool {
	return p.presented.id != "" && p.chosen >= 0 && liveRowIndex(p.results, p.presented) == p.chosen
}

// liveRowIndex finds the row drawn as shown among rows by its stable identity. It is -1 when the row is gone or
// ambiguous, or when it no longer offers an action where one was drawn: a disabled row, or one whose action was
// withdrawn or disabled since.
func liveRowIndex(rows []search.Item, shown presentedChoice) int {
	i := uniqueRowIndex(rows, shown.identity())
	if i < 0 || rows[i].Disabled {
		return -1
	}
	if action, ok := rows[i].DefaultAction(); shown.hasAction && (!ok || action.Disabled != "") {
		return -1
	}
	return i
}

// admitPresentedChoice binds a key to the row last drawn unless the user explicitly moved the choice.
// A removed row is never replaced by another row under the same key press.
func (p *Palette) admitPresentedChoice() bool {
	shown := p.presented
	if p.choiceLost {
		return false
	}
	if shown.view == nil || shown.view != p.cur() || shown.query != strings.TrimSpace(p.queryText()) || shown.shows != p.shows {
		return true
	}
	if shown.invalid {
		return false
	}
	if p.choicePinned {
		return p.choiceVersion == p.rowsVersion || p.pinnedChoiceIsTheDrawnRow()
	}
	if shown.version == p.rowsVersion {
		return true
	}
	if shown.id != "" {
		i := liveRowIndex(p.results, shown)
		if i >= 0 {
			p.chosen = i
		}
		return i >= 0
	}
	if shown.publication == 0 {
		return false
	}
	match := -1
	for i, row := range p.results {
		if row.Provider == shown.provider && row.Source == shown.source && row.Publication == shown.publication {
			if match >= 0 {
				return false
			}
			match = i
		}
	}
	if match >= 0 {
		p.chosen = match
		return true
	}
	return false
}

// runDefault runs the first action of the chosen row: what Enter does. At the root the query is remembered
// first, and the row is learned by runRowAction when its action succeeds.
func (p *Palette) runDefault() {
	it := p.actionableItem()
	diag.ActionTrace("primary", logx.F{"has_item": it != nil, "menu_open": p.actionsOpen})
	if it == nil {
		return
	}
	action, ok := it.DefaultAction()
	if !ok {
		return
	}
	p.rememberQuery(strings.TrimSpace(p.queryText()))
	p.runRowAction(it.LearnKey, action)
}

// RunAction runs an action the way choosing it in the palette does, dismissal policy included. A global shortcut
// runs its row's action through it.
func (p *Palette) RunAction(a search.Action) {
	p.runAction(a)
	p.touch()
}

// runAction runs an action and then applies its dismissal policy. Every way of running an action goes through
// here, so the policy holds for Enter, for the action menu and for a row's own shortcut.
func (p *Palette) runAction(a search.Action) {
	pushes, outer := p.pushes, p.running
	p.running = a.Title
	a.Run(p)
	p.running = outer
	switch a.Dismiss {
	case search.DismissAlways:
		p.hideAfterAction()
	case search.DismissAuto:
		if p.pushes == pushes {
			p.hideAfterAction()
		}
	}
}

// onEnter is Enter in the input: run the action the menu has selected, submit the text of an input-driven
// view, or run the chosen row's first action.
func (p *Palette) onEnter() {
	v := p.cur()
	q := strings.TrimSpace(p.queryText())
	if stripHadKeyboard := p.strip.focused; stripHadKeyboard && !p.actionsOpen {
		// Enter on a card that went away runs the one in its place, which the strip rings; with none left it runs
		// nothing, rather than a row the screen did not show chosen.
		p.reconcileStrip()
		if card, ok := p.focusedCard(); ok {
			p.runCardPrimary(card)
		}
		return
	}
	diag.ActionTrace("enter", logx.F{"menu_open": p.actionsOpen, "same_view": p.shownView == v, "same_query": p.shownQuery == q, "body": v.Body != nil})
	unseen := v.Providers != nil && !p.choicePinned && (p.presented.view != v || p.presented.query != q || p.presented.shows != p.shows)
	if v.Body == nil && !p.actionsOpen && (p.shownView != v || p.shownQuery != q || unseen) {
		p.defaultEnter = &defaultEnterIntent{view: v, query: q, shows: p.shows}
		if p.shownView == v && p.shownQuery == q && v.Providers != nil {
			p.defaultEnter.gen = p.coordinator(v).Gen()
		} else {
			if v.SingleSnapshot && v.Providers != nil {
				p.search()
				if p.defaultEnter != nil {
					p.defaultEnter.gen = p.coordinator(v).Gen()
				}
			} else {
				if v.Providers != nil {
					p.defaultEnter.gen = p.coordinator(v).Gen() + 1
				}
				p.search()
			}
		}
		return
	}
	switch {
	case p.actionsOpen:
		p.runMenuAction(p.actChosen)
	case v.Body != nil:
		if v.OnSubmit != nil {
			q := strings.TrimSpace(p.queryText())
			if !v.KeepQuery {
				p.clearQuery()
			}
			v.OnSubmit(q)
		}
	default:
		shown := p.presented
		if p.admitPresentedChoice() {
			if p.usesPresentedActions() {
				if shown.hasAction {
					p.rememberQuery(q)
					p.runRowAction(shown.learnKey, shown.action)
				}
			} else {
				p.runDefault()
			}
		}
	}
}

func (p *Palette) resolveDefaultEnter(v *View, q string, settled bool) {
	i := p.defaultEnter
	if i == nil || !settled || i.view != v || i.query != q || i.shows != p.shows || p.cur() != v || p.shownView != v || p.shownQuery != q || strings.TrimSpace(p.queryText()) != q || !p.Visible() || p.actionsOpen || i.gen != 0 && (v.coord == nil || v.coord.Gen() != i.gen) {
		return
	}
	if p.presented.view != v || p.presented.query != q || p.presented.shows != p.shows {
		return
	}
	p.defaultEnter = nil
	if p.presented.hasAction {
		p.rememberQuery(q)
		p.runRowAction(p.presented.learnKey, p.presented.action)
	}
}

// runMenuAction closes the action menu and runs its action at index i, when there is one.
func (p *Palette) runMenuAction(i int) {
	acts := p.filteredMenuActions()
	widgetMenu := strings.HasPrefix(p.menuOwner, widgetMenuOwner)
	if widgetMenu {
		// A widget menu runs what was last drawn, and only while its card still offers it: a refresh that replaced the
		// card before the redraw leaves the key nothing to run.
		if p.menuDrawnOwner != p.menuOwner {
			return
		}
		acts = p.menuDrawn
	}
	if i < 0 || i >= len(acts) || acts[i].Disabled != "" || acts[i].Run == nil {
		return
	}
	action := acts[i]
	if widgetMenu && !p.cardMenuStillOffers(action) {
		return
	}
	key, rowAction := p.chosenRowKey()
	p.closeActionMenu()
	if rowAction {
		p.runRowAction(key, action)
		return
	}
	p.runAction(action)
}

// chosenRowKey is the learn key of the chosen row, and whether the actions the menu and the shortcuts run belong to a
// row: they belong to the page instead where no row is actionable.
func (p *Palette) chosenRowKey() (key string, isRow bool) {
	if p.strip.focused {
		return "", false
	}
	if it := p.actionableItem(); it != nil {
		return it.LearnKey, true
	}
	return "", false
}
