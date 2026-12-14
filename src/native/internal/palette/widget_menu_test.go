package palette

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

func TestRowShortcutsWaitWhileTheCardsMenuIsOpen(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.key(Mod, ui.Key1)
	h.key(Mod|ui.Shift, ui.KeyDown)
	if len(ran) != 0 || !h.p.actionsOpen || h.p.strip.pagesVersion != 0 {
		t.Fatalf("with the menu open: ran %v, open %v, pages flipped %d", ran, h.p.actionsOpen, h.p.strip.pagesVersion)
	}
	h.key(Mod, ui.KeyE)
	if !slices.Equal(ran, []string{"second c"}) || h.p.actionsOpen {
		t.Fatalf("a listed shortcut: ran %v, open %v", ran, h.p.actionsOpen)
	}
}

// shows the new cards, and the keyboard and an open menu have not followed them yet.
func TestAQueryThatHidesTheStripClosesACardsMenuOnASingleSnapshotRoot(t *testing.T) {
	var ran []string
	root := stripRoot(&ran)
	root.SingleSnapshot = true
	root.Providers = func() []search.Provider {
		return []search.Provider{fixedProvider("rows", search.Item{ID: "x", Title: "x"})}
	}
	h := newHarness(t, root, true)
	h.key(0, ui.KeyDown)
	h.key(Mod, ui.KeyK)
	h.p.shownView, h.p.shownQuery = root, "x"
	h.p.SetQuery("x")
	if h.p.actionsOpen {
		t.Fatalf("a query that hid the strip left the menu of %q open", h.p.menuOwner)
	}
}

func TestEnterInAMenuWhoseFilterIsNotDrawnYetRunsNothing(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(0, ui.KeyDown)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery, h.p.actChosen = "zzz", 0
	h.p.runMenuAction(h.p.actChosen)
	if len(ran) != 0 {
		t.Fatalf("Enter before the menu drew its filter ran %v, a row the filtered menu does not show", ran)
	}
}

func TestAFilterTypedBeforeTheMenuRedrawsRunsItsFirstMatch(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery, h.p.actChosen = "hide", 0
	h.p.runMenuAction(h.p.actChosen)
	if !slices.Equal(ran, []string{"hide a"}) {
		t.Fatalf("Enter after typing a filter ran %v, want its only match, hide a", ran)
	}
}

func TestKeysRightAfterOpeningACardsMenuActOnItsActions(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.p.openActionMenu(0)
	h.p.moveMenuChoice(1)
	if h.p.actChosen != 1 {
		t.Fatalf("↓ before the menu's first frame chose row %d, want 1", h.p.actChosen)
	}
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	if !slices.Equal(ran, []string{"second c"}) {
		t.Fatalf("⌘E before the menu's first frame ran %v, want second c", ran)
	}
}

func TestAShortcutInAFilteredCardMenuRunsAnActionItOpenedWith(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery = "open"
	h.frame()
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	if !slices.Equal(ran, []string{"second c"}) {
		t.Fatalf("⌘E in a menu filtered to open c ran %v, want second c, which the menu offered as it opened", ran)
	}
}

func TestControlArrowDownRightAfterClearingTheFieldReachesTheStrip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.typeText("a")
	h.frame()
	h.p.query.setByHost("")
	if !h.p.toggleStrip() || h.focusedCardKey() != "a" {
		t.Fatalf("Control-ArrowDown right after clearing the field focused %q, want the first card", h.focusedCardKey())
	}
}

func TestEnterAfterArrowLeftClosedTheMenuRunsThePagesChoice(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(Mod, ui.KeyK)
	if !h.p.actionsOpen {
		t.Fatal("⌘K did not open the chosen row's menu")
	}
	h.tt.Key(0, ui.KeyLeft)
	h.tt.Key(0, ui.KeyEnter)
	if len(ran) != 1 {
		t.Fatalf("Enter after ← closed the menu ran %v, want the chosen row's action", ran)
	}
}

func TestCommandDigitsReachThePageOnACardWithoutRows(t *testing.T) {
	var ran []string
	root := stripRoot(&ran)
	root.Actions = func() []search.Action {
		return []search.Action{{Title: "page", Mods: Mod, Key: ui.Key1, Run: func(search.Host) { ran = append(ran, "page") }}}
	}
	h := newHarness(t, root, true)
	h.key(0, ui.KeyDown)
	h.key(Mod, ui.Key1)
	if !slices.Equal(ran, []string{"page"}) {
		t.Fatalf("⌘1 on a card without rows ran %v, want the page's shortcut", ran)
	}
}

func TestArrowsSurviveCardsVanishingBetweenReads(t *testing.T) {
	for offset := 1; offset <= 4; offset++ {
		var ran []string
		deck := &stripDeck{}
		h := newHarness(t, stripRootWith(&ran, deck), true)
		h.key(0, ui.KeyDown)
		deck.emptyFrom = deck.reads + offset
		h.key(0, ui.KeyRight)
		h.key(0, ui.KeyLeft)
		h.key(0, ui.KeyEnter)
	}
}

func TestAQueryTheHostSetsLeavesTheStrip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(0, ui.KeyDown)
	h.p.SetQuery("al")
	h.frame()
	if h.p.strip.focused {
		t.Fatal("a query the host set left the keyboard on the hidden strip")
	}
	h.key(0, ui.KeyEscape)
	if h.win.visible {
		t.Fatal("Escape after a host query did not hide the palette")
	}
}

func TestAMenuOnlyActionIsNeverACardsPrimary(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRootWith(&ran, &stripDeck{preview: true}), true)
	h.key(ui.Ctrl, ui.KeyDown)
	card, _ := h.p.focusedCard()
	if look := h.p.footerLook(h.p.Top()); look.primary.Title != "open a" {
		t.Fatalf("footer says Enter runs %q, want open a", look.primary.Title)
	}
	h.p.drawnCard(card, "a", false).OnClick()
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open a", "open a"}) {
		t.Fatalf("click and Enter ran %v, want open a twice", ran)
	}
}

func TestCommandDigitsReachThePageWhenTheRowHasNoAction(t *testing.T) {
	var ran []string
	root := stripRoot(&ran)
	cards := root.Widgets.Cards
	root.Widgets.Cards = func() []WidgetCard {
		out := cards()
		for i := range out {
			out[i].ItemActions = make([]*search.Action, len(out[i].ItemActions))
		}
		return out
	}
	root.Actions = func() []search.Action {
		return []search.Action{{Title: "page", Mods: Mod, Key: ui.Key1, Run: func(search.Host) { ran = append(ran, "page") }}}
	}
	h := newHarness(t, root, true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.Key1)
	if !slices.Equal(ran, []string{"page"}) {
		t.Fatalf("⌘1 on a row without an action ran %v, want the page's shortcut", ran)
	}
}

func TestRootRowReloadKeepsTheCardMenuOpen(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(Mod, ui.KeyK)
	h.p.ReloadRows()
	h.frame()
	if !h.p.actionsOpen || h.p.menuOwner != widgetMenuOwner+"a" {
		t.Fatalf("reloading search rows closed or retargeted the widget menu: %q", h.p.menuOwner)
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open a"}) {
		t.Fatalf("Enter ran %v after the row reload", ran)
	}
}

func TestEnterInTheMenuRunsNothingTheCardNoLongerOffers(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.renamed = true })
	h.p.runMenuAction(h.p.actChosen)
	if len(ran) != 0 {
		t.Fatalf("Enter ran %v, an action the card no longer offers", ran)
	}
}

func TestEnterInTheMenuRunsNothingTheCardRetargeted(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.retargeted = true })
	h.p.runMenuAction(h.p.actChosen)
	if len(ran) != 0 {
		t.Fatalf("Enter ran %v, the old target of an action the card now points elsewhere", ran)
	}
}

func TestARefreshDrawnBetweenArrowAndEnterKeepsTheChosenAction(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery = "open"
	h.drawRefresh(deck, func() { deck.short = false })
	h.frame()
	h.p.menuQuery, h.p.actChosen = "", 0
	h.p.moveMenuChoice(1)
	h.p.touch()
	h.frame()
	h.p.runMenuAction(h.p.actChosen)
	if !slices.Equal(ran, []string{"hide c"}) {
		t.Fatalf("↓ chose hide c, then a frame drew the refreshed menu and Enter ran %v", ran)
	}
}
