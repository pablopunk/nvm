package palette

import (
	"fmt"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/search"
)

func (p *Palette) openActionMenu(chosen int) {
	if !p.admitPresentedChoice() {
		return
	}
	if p.usesPresentedActions() {
		p.buildMenuFrom(p.presented.actions)
	} else {
		p.buildMenuFrom(p.actions())
	}
	p.menuOwner = p.menuOwnerKey()
	p.menuActionsVersion = p.pageActionsVersion()
	p.actionsOpen, p.actChosen = true, chosen
	p.menuQuery = ""
	p.menuRanked = nil
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	p.menuScroll = ui.ScrollState{}
	p.menuReveal = true
	p.menuPointer = pointerAt{}
	p.choicePinned = true
	p.focusList = false
	p.menuInput.Focus()
}

func (p *Palette) closeActionMenu() {
	diag.ActionTrace("menu-close", logx.F{"was_open": p.actionsOpen})
	p.resetActionMenu()
	p.focusInput()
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
	if !p.actionsOpen || p.usesPresentedActions() {
		return
	}
	version := p.pageActionsVersion()
	if version == p.menuActionsVersion {
		return
	}
	p.menuActionsVersion = version
	p.buildMenuFrom(p.actions())
}

// buildMenuFrom makes the open menu from source: the drawn row's actions when keys run what was drawn, the live ones
// otherwise. The menu lists the visible ones, and the shortcuts of all of them resolve against the same set.
func (p *Palette) buildMenuFrom(source []search.Action) {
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
	p.actChosen = max(0, min(p.actChosen+delta, len(p.filteredMenuActions())-1))
	p.menuReveal = true
}

func (p *Palette) menuChanged() { p.actChosen = 0; p.menuReveal = true }

func (p *Palette) menuTextKey(key ui.TextKey) bool {
	if key.Mods == 0 && key.Key == ui.KeyEnter && !p.actionsOpen {
		p.onEnter() // the menu closed before this key arrived, while its field still held focus: the key is the page's
		return true
	}
	if p.actionsOpen && (key.Mods == 0 && key.Key == ui.KeyEscape || key.Mods == Mod && key.Key == ui.KeyK) {
		p.closeActionMenu() // as it arrives: a shortcut would wait for the frame, behind a key typed right after it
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

func (p *Palette) actionPanel() {
	c := ui.Current()
	p.rebuildMenuWhenPageActionsChange()
	var rowAction []int
	_, height := p.desiredSize()
	if viewport := c.Root().Bounds(); viewport.H > 0 {
		height = int(viewport.H)
	}
	events := design.SearchableActionMenu(design.MenuSearch{
		Query: &p.menuQuery, Input: &p.menuInput, Scroll: &p.menuScroll, Reveal: &p.menuReveal,
		Changed: p.menuChanged, OnKey: p.menuTextKey, MaxHeight: float32(max(48, min(300, height-100))),
	}, func() []design.MenuRow {
		acts := p.filteredMenuActions()
		p.actChosen = min(p.actChosen, len(acts)-1)
		var rows []design.MenuRow
		rows, rowAction = actionMenuRows(acts, p.actChosen, p.menuQuery)
		return rows
	})
	p.menuReveal = false
	if events.Hovered >= 0 && rowAction[events.Hovered] >= 0 {
		pointer := pointerAt{x: events.X, y: events.Y, known: true}
		if !p.menuPointer.known || pointer.x != p.menuPointer.x || pointer.y != p.menuPointer.y {
			p.actChosen = rowAction[events.Hovered]
		}
		p.menuPointer = pointer
	}
	if events.Clicked >= 0 && rowAction[events.Clicked] >= 0 {
		p.runMenuAction(rowAction[events.Clicked])
	}
	if events.Submitted {
		p.runMenuAction(p.actChosen)
	}
}

func (p *Palette) menuOwnerKey() string {
	if row := p.chosenItem(); row != nil {
		return fmt.Sprintf("%q:%q:%q:%q:%d:%d", row.Provider, row.Source, row.Kind, row.ID, row.Publication, p.rowsVersion)
	}
	return ""
}

func (p *Palette) resetActionMenu() {
	p.actionsOpen = false
	p.menuQuery = ""
	p.menuSnapshot = nil
	p.menuSource = nil
	p.menuRanked = nil
}
