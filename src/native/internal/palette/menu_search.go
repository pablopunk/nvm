package palette

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/search"
)

func (p *Palette) openActionMenu(chosen int) {
	var actions []search.Action
	var owner string
	if p.strip.focused {
		card, ok := p.focusedCard()
		if !ok {
			return
		}
		actions, owner = card.menuActions(), widgetMenuOwner+card.Key
		if len(menuActionsFrom(actions)) == 0 {
			return
		}
	} else {
		if !p.admitPresentedChoice() {
			return
		}
		if p.usesPresentedActions() {
			actions = p.presented.actions
		} else {
			actions = p.actions()
		}
		owner = p.menuOwnerKey()
	}
	p.buildMenuFrom(actions)
	p.menuOwner = owner
	p.menuClosedItself = false
	p.menuActionsVersion = p.pageActionsVersion()
	p.actionsOpen, p.actChosen = true, chosen
	p.setMenuQuery("")
	p.menuRanked = nil
	p.clampMenuChoice()
	if strings.HasPrefix(owner, widgetMenuOwner) {
		// A card's menu opens from the card as drawn, so its keys act on those actions before the menu's first frame.
		p.menuDrawn, p.menuDrawnSource, p.menuDrawnOwner = p.filteredMenuActions(), p.menuSource, owner
		p.menuSeen = slices.Clone(p.menuDrawn)
	}
	p.menuReveal = true
	p.choicePinned = true
	p.focusList = false
	p.wantFocus = false
	p.touch()
}

func (p *Palette) closeActionMenu() {
	diag.ActionTrace("menu-close", logx.F{"was_open": p.actionsOpen})
	p.resetActionMenu()
	p.focusInput()
}

// invalidateActionMenu leaves focus on the closing field until the frame removes it so keys already
// headed to the menu cannot run a page action.
func (p *Palette) invalidateActionMenu() {
	p.resetActionMenu()
	p.menuClosedItself = true
	p.requestInputFocus()
	p.touch()
}

// ActionMenuOpen reports whether the action menu is open, on the palette or on its focused side page.
func (p *Palette) ActionMenuOpen() bool {
	if side := p.cur().sideNow(); side.Focused() && side.shell != nil && side.shell.actionsOpen {
		return true
	}
	return p.actionsOpen
}

// pageActionsVersion is the version of the page's actions, or empty when the page names none.
func (p *Palette) pageActionsVersion() string {
	if v := p.cur(); v.ActionsVersion != nil {
		return v.ActionsVersion()
	}
	return ""
}

// rebuildMenuWhenPageActionsChange builds the open menu again from the page's actions when their version moved since
// it opened, keeping what the user typed in the menu's search.
func (p *Palette) rebuildMenuWhenPageActionsChange() {
	if !p.actionsOpen || p.strip.focused || p.usesPresentedActions() {
		return
	}
	version := p.pageActionsVersion()
	if version == p.menuActionsVersion {
		return
	}
	p.menuActionsVersion = version
	p.buildMenuFrom(p.actions())
	p.clampMenuChoice()
}

// buildMenuFrom makes the open menu from source: the drawn row's actions when keys run what was drawn, the live ones
// otherwise. The menu lists the visible ones, and the shortcuts of all of them resolve against the same set.
func (p *Palette) buildMenuFrom(source []search.Action) {
	p.menuBuild++
	p.menuSource = append([]search.Action(nil), source...)
	p.menuSnapshot = menuActionsFrom(p.menuSource)
	p.menuRanked = nil
}

func (p *Palette) filteredMenuActions() []search.Action {
	if !p.actionsOpen {
		return rankedMenuActions(p.menuActions(), p.menuQuery)
	}
	if p.menuRanked == nil || p.menuRankedQuery != p.menuQuery {
		p.menuRanked = rankedMenuActions(p.menuSnapshot, p.menuQuery)
		p.menuRankedQuery = p.menuQuery
	}
	return p.menuRanked
}

func (p *Palette) moveMenuChoice(delta int) {
	p.actChosen = max(0, min(p.actChosen+delta, len(p.menuMovesOver())-1))
	p.menuReveal = true
}

// menuMovesOver are the actions the arrows move the choice over: a widget menu's as last drawn, so a refresh not yet
// drawn moves no choice; another menu's as it lists them.
func (p *Palette) menuMovesOver() []search.Action {
	if strings.HasPrefix(p.menuOwner, widgetMenuOwner) {
		return p.widgetMenuShown()
	}
	return p.filteredMenuActions()
}

// widgetMenuSeen are a widget menu's drawn actions, in the card's order, that it has shown as rows: its rows, arrows,
// Enter and shortcuts all answer from them, so an action a refresh added under a filter waits until a row shows it.
func (p *Palette) widgetMenuSeen() []search.Action {
	return slices.DeleteFunc(slices.Clone(p.menuDrawnSource), func(a search.Action) bool {
		return !containsSameAction(p.menuSeen, a)
	})
}

// rememberSeenMenuRows adds the rows a widget menu draws now to what it has shown.
func (p *Palette) rememberSeenMenuRows() {
	if !strings.HasPrefix(p.menuOwner, widgetMenuOwner) {
		return
	}
	for _, a := range p.menuDrawn {
		if !containsSameAction(p.menuSeen, a) {
			p.menuSeen = append(p.menuSeen, a)
		}
	}
}

// containsSameAction reports whether actions hold action: the same title and payload.
func containsSameAction(actions []search.Action, action search.Action) bool {
	return slices.ContainsFunc(actions, func(a search.Action) bool { return a.Title == action.Title && a.Payload == action.Payload })
}

// widgetMenuShown are a widget menu's rows: the actions its card had when the menu was last drawn, filtered by what
// the user typed since. A refresh reaches them only as it is drawn; the user's own filter applies at once.
func (p *Palette) widgetMenuShown() []search.Action {
	return rankedMenuActions(menuActionsFrom(p.widgetMenuSeen()), p.menuQuery)
}

// widgetMenuChoice is the action a widget menu's choice names among the rows its keys answer from.
func (p *Palette) widgetMenuChoice() (search.Action, bool) {
	if !strings.HasPrefix(p.menuOwner, widgetMenuOwner) || p.menuDrawnOwner != p.menuOwner {
		return search.Action{}, false
	}
	shown := p.widgetMenuShown()
	if p.actChosen < 0 || p.actChosen >= len(shown) {
		return search.Action{}, false
	}
	return shown[p.actChosen], true
}

// keepWidgetChoiceOn keeps a widget menu's choice on the action it named before a refresh was drawn, as rows are
// added or removed around it, and redraws so the row shows chosen. Arrows and Enter then mean the same action whether
// or not a frame lands between them.
func (p *Palette) keepWidgetChoiceOn(chosen search.Action, had bool) {
	if !had {
		return
	}
	at := slices.IndexFunc(p.widgetMenuShown(), func(a search.Action) bool { return a.Title == chosen.Title && a.Payload == chosen.Payload })
	if at < 0 || at == p.actChosen {
		return
	}
	p.actChosen = at
	if p.win != nil {
		p.post(func() {})
	}
}

// clampWidgetChoiceToTheDrawnMenu keeps a widget menu's choice on a row as the menu is drawn shorter, as a row's menu
// does, and redraws so the row shows chosen. Until then the old rows are on screen and the choice stays on them.
func (p *Palette) clampWidgetChoiceToTheDrawnMenu() {
	if !strings.HasPrefix(p.menuOwner, widgetMenuOwner) || len(p.menuDrawn) == 0 || p.actChosen < len(p.menuDrawn) {
		return
	}
	p.actChosen = len(p.menuDrawn) - 1
	if p.win != nil {
		p.post(func() {})
	}
}

// clampMenuChoice keeps the menu's choice on one of the actions the menu lists.
func (p *Palette) clampMenuChoice() {
	p.actChosen = max(0, min(p.actChosen, len(p.filteredMenuActions())-1))
}

// onMenuQueryChange follows an edit of the user's in the menu's search field: the rows filter, and the first is chosen.
func (p *Palette) onMenuQueryChange() {
	if !p.actionsOpen {
		return
	}
	p.menuQuery = p.menuQueryIn.Peek()
	p.actChosen = 0
	p.menuReveal = true
	p.touch()
}

// setMenuQuery puts text in the menu's search field, as opening the menu clears it.
func (p *Palette) setMenuQuery(text string) {
	p.menuQuery = text
	if p.menuQueryIn != nil {
		p.menuQueryIn.Set(text)
	}
}

// menuTextKey sees the keys of the menu's search field before the field takes them, so the menu acts on them as they
// arrive, in order with the keys typed after them.
func (p *Palette) menuTextKey(key ui.TextKey) bool {
	defer p.touch()
	if !p.actionsOpen {
		if !p.menuClosedItself && key.Mods == 0 && key.Key == ui.KeyEnter {
			p.onEnter()
		}
		return true
	}
	if key.Mods == 0 && key.Key == ui.KeyEscape || key.Mods == Mod && key.Key == ui.KeyK {
		p.closeActionMenu()
		return true
	}
	if key.Mods == 0 && key.Key == ui.KeyLeft && key.Text() == "" {
		p.closeActionMenu()
		return true
	}
	if key.Mods == 0 && (key.Key == ui.KeyDown || key.Key == ui.KeyUp) {
		delta := 1
		if key.Key == ui.KeyUp {
			delta = -1
		}
		p.moveMenuChoice(delta)
		return true
	}
	return false
}

// actionPanels draws the open action menu: the palette's, or its focused side's.
func (p *Palette) actionPanels() {
	ui.DynamicOn(p.openMenuOwner, func(owner *Palette) {
		if owner != nil {
			owner.actionPanel()
		}
	})
}

// openMenuOwner is the palette whose action menu is open, or nil.
func (p *Palette) openMenuOwner() *Palette {
	p.revision()
	if side := p.cur().sideNow(); side.Focused() && side.shell != nil && side.shell.actionsOpen {
		return side.shell
	}
	if p.actionsOpen {
		return p
	}
	return nil
}

// menuShape is what makes the menu's rows anew: the actions it was built from and the query filtering them. The choice
// moving only moves the plate.
type menuShape struct {
	build uint64
	query string
}

// actionPanel draws the action menu of the chosen row or the page: its search field over the actions it filters. The
// field takes the keyboard as the menu opens.
func (p *Palette) actionPanel() {
	size := ui.Current().Size()
	chosen := ui.NewMemo(func() int { p.revision(); return p.actChosen })
	isChosen := ui.NewSelector[int](chosen)
	shape := ui.NewMemo(func() menuShape {
		p.revision()
		p.rebuildMenuWhenPageActionsChange()
		return menuShape{build: p.menuBuild, query: p.menuQuery}
	})
	var rowAction []int
	design.SearchableActionMenu(design.MenuSearch{
		Query: p.menuQueryIn, Input: &p.menuInput, Reveal: p.revealsMenuChoice,
		MaxHeight: func() float32 { return max(48, min(300, size.Get().Height-100)) },
		OnChange:  p.onMenuQueryChange, OnSubmit: p.submitMenu, OnKey: p.menuTextKey,
	}, func() []design.MenuRow {
		shape.Get()
		var rows []design.MenuRow
		chosenBefore, hadChoice := p.widgetMenuChoice()
		p.menuDrawn, p.menuDrawnSource, p.menuDrawnOwner = p.filteredMenuActions(), p.menuSource, p.menuOwner
		p.rememberSeenMenuRows()
		p.keepWidgetChoiceOn(chosenBefore, hadChoice)
		p.clampWidgetChoiceToTheDrawnMenu()
		rows, rowAction = actionMenuRows(p.menuDrawn, -1, p.menuQuery)
		for i, action := range rowAction {
			if action >= 0 {
				rows[i].IsSelected = func() bool { return isChosen.Is(action) }
			}
		}
		return rows
	}, design.MenuActions{
		OnClick: func(row int) {
			if action := rowAction[row]; action >= 0 {
				p.runMenuAction(action)
				p.touch()
			}
		},
		OnPointerMove: func(row int) {
			if action := rowAction[row]; action >= 0 && action != p.actChosen {
				p.actChosen, p.menuReveal = action, false
				p.touch()
			}
		},
	})
	if p.menuInput != nil {
		p.menuInput.AutoFocus()
	}
}

// revealsMenuChoice reports whether the row the choice moves to scrolls into view: after the keys or the query moved
// the choice, not after the pointer did.
func (p *Palette) revealsMenuChoice() bool { return p.menuReveal }

// submitMenu is Enter in the menu's search field: the chosen action runs.
func (p *Palette) submitMenu() {
	if p.actionsOpen {
		p.runMenuAction(p.actChosen)
		p.touch()
	}
}

// widgetMenuOwner starts the owner key of a widget card's action menu.
const widgetMenuOwner = "widget:"

func (p *Palette) menuOwnerKey() string {
	if p.strip.focused {
		return widgetMenuOwner + p.strip.key
	}
	if row := p.chosenItem(); row != nil {
		return fmt.Sprintf("%q:%q:%q:%q:%d:%d", row.Provider, row.Source, row.Kind, row.ID, row.Publication, p.rowsVersion)
	}
	return ""
}

func (p *Palette) resetActionMenu() {
	p.menuClosedItself = false
	p.actionsOpen = false
	p.setMenuQuery("")
	p.menuSnapshot = nil
	p.menuSource = nil
	p.menuDrawn, p.menuDrawnSource, p.menuDrawnOwner = nil, nil, ""
	p.menuSeen = nil
	p.menuRanked = nil
}
