package palette

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// drawRefresh lets deck publish change and draws the strip with it, without running what the draw queued: the strip
func (h *harness) drawRefresh(deck *stripDeck, change func()) {
	deck.refresh(change)
	h.p.touch()
}

func TestACardsMenuClosesWithTheCardAndTheKeyboardMovesOn(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.refresh(func() { deck.gone["b"] = true })
	h.p.WidgetsChanged()
	h.frame()
	h.frame()
	if h.p.actionsOpen || h.focusedCardKey() != "c" {
		t.Fatalf("menu open = %v on %q, focused %q; want the menu closed and c focused", h.p.actionsOpen, h.p.menuOwner, h.focusedCardKey())
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open c"}) {
		t.Fatalf("Enter ran %v, want the card now focused", ran)
	}
}

func TestKeysBeforeARefreshIsDrawnActOnTheCardsTheStripShows(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	deck.refresh(func() { deck.gone["b"] = true })
	h.p.WidgetsChanged()
	h.p.onEnter()
	if !slices.Equal(ran, []string{"open b"}) {
		t.Fatalf("Enter before the redraw ran %v, want the card the strip still shows focused", ran)
	}
	h.frame()
	h.frame()
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open b", "open c"}) {
		t.Fatalf("Enter after the redraw ran %v, want the card now in its place", ran)
	}
}

func TestEnterRunsTheCardTheStripRingsInPlaceOfOneThatWentAway(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.drawRefresh(deck, func() { deck.gone["b"] = true })
	if focus := h.p.stripFocusIn(h.p.stripCards()); focus != "c" {
		t.Fatalf("the strip rings %q in place of the card that went away, want c", focus)
	}
	h.p.onEnter()
	if !slices.Equal(ran, []string{"open c"}) {
		t.Fatalf("Enter ran %v, want the card the strip rings", ran)
	}
}

func TestEnterAfterTheLastCardWentAwayRunsNoRow(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.drawRefresh(deck, func() { deck.emptyFrom = deck.reads + 1 })
	h.key(0, ui.KeyEnter)
	if len(ran) != 0 || h.p.strip.focused {
		t.Fatalf("Enter after the strip emptied ran %v, focused %v; want nothing run and the field back", ran, h.p.strip.focused)
	}
}

func TestCommandKOpensTheMenuOfTheCardTheStripRings(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.drawRefresh(deck, func() { deck.gone["b"] = true })
	h.key(Mod, ui.KeyK)
	if !h.p.actionsOpen || h.p.menuOwner != widgetMenuOwner+"c" {
		t.Fatalf("⌘K on a replaced card: open %v, owner %q; want the menu of the ringed card c", h.p.actionsOpen, h.p.menuOwner)
	}
}

func TestAMenuOpenedOnTheRingedCardStaysOpenWhenTheLastCardWentAway(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.drawRefresh(deck, func() { deck.gone["c"] = true })
	h.key(Mod, ui.KeyK)
	h.frame()
	if !h.p.actionsOpen || h.p.menuOwner != widgetMenuOwner+"b" || h.focusedCardKey() != "b" {
		t.Fatalf("menu open %v on %q, focused %q; want the menu of b, the card the strip rang, still open", h.p.actionsOpen, h.p.menuOwner, h.focusedCardKey())
	}
}

func TestArrowsInAMenuBeforeItsRedrawMoveOverWhatItShows(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown)
	h.drawRefresh(deck, func() { deck.short = true })
	h.p.reconcileStrip()
	h.p.moveMenuChoice(1)
	h.p.runMenuAction(h.p.actChosen)
	if !slices.Equal(ran, []string{"hide c"}) {
		t.Fatalf("↓ and Enter before the menu redrew ran %v, want hide c, the row it shows chosen", ran)
	}
}

func TestARowsRefreshKeepsAMenuOpenedOnTheRingedCard(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.drawRefresh(deck, func() { deck.gone["c"] = true })
	h.tt.Key(Mod, ui.KeyK)
	h.p.ReloadRows()
	h.frame()
	if !h.p.actionsOpen || h.p.menuOwner != widgetMenuOwner+"b" {
		t.Fatalf("a rows refresh before the strip followed its cards: menu open %v on %q, want b's", h.p.actionsOpen, h.p.menuOwner)
	}
}

func TestArrowsInAMenuWhoseCardRefreshedMoveOverTheRowsShown(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.key(0, ui.KeyDown)
	h.drawRefresh(deck, func() { deck.short = false })
	h.p.reconcileStrip()
	h.p.moveMenuChoice(1)
	if h.p.actChosen != 1 {
		t.Fatalf("↓ before the menu redrew chose row %d, want 1, the last of the two it shows", h.p.actChosen)
	}
}

func TestAShortcutARefreshAddedRunsOnceTheMenuShowedIt(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.short = false })
	h.frame()
	h.p.menuQuery = "open"
	h.frame()
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	if !slices.Equal(ran, []string{"second c"}) {
		t.Fatalf("⌘E under a filter ran %v, want second c, which the menu showed after the refresh", ran)
	}
}

func TestArrowsAndEnterReachARefreshAddedActionOnlyOnceShown(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery = "open"
	h.drawRefresh(deck, func() { deck.short = false })
	h.frame()
	h.p.menuQuery, h.p.actChosen = "", 0
	h.p.moveMenuChoice(1)
	h.p.runMenuAction(h.p.actChosen)
	if slices.Contains(ran, "second c") {
		t.Fatalf("↓ and Enter ran %v, an action a refresh added that the menu never showed", ran)
	}
}

func TestAShortcutARefreshAddedUnderAFilterRunsNothingUntilShown(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery = "open"
	h.drawRefresh(deck, func() { deck.short = false })
	h.frame()
	h.p.menuQuery = ""
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	if len(ran) != 0 {
		t.Fatalf("⌘E after clearing the filter ran %v before the menu ever showed the action", ran)
	}
}

func TestAShortcutARefreshAddedUnderAFilterRunsNothing(t *testing.T) {
	var ran []string
	deck := &stripDeck{short: true}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.p.menuQuery = "open"
	h.drawRefresh(deck, func() { deck.short = false })
	h.frame()
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	if len(ran) != 0 {
		t.Fatalf("⌘E ran %v, an action a refresh added while the menu was filtered and never showed", ran)
	}
}

func TestEnterInAMenuBeforeItsRedrawRunsWhatItShows(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.refresh(func() { deck.gone["b"] = true })
	h.p.WidgetsChanged()
	h.p.runMenuAction(h.p.actChosen)
	if !slices.Equal(ran, []string{"open b"}) {
		t.Fatalf("Enter before the strip redrew ran %v, want the action the menu shows", ran)
	}
}

func TestAShortcutBeforeAReplacedCardsMenuClosesRunsNothing(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.gone["b"] = true })
	h.p.runActionShortcut(ui.KeyEvent{Key: ui.KeyE, Mods: Mod})
	h.p.runMenuAction(h.p.actChosen)
	if len(ran) != 0 {
		t.Fatalf("keys before the menu redrew ran %v, actions of a card the menu did not show", ran)
	}
	h.frame()
	if h.p.actionsOpen {
		t.Fatalf("the menu of b stayed open on %q after b went away", h.p.menuOwner)
	}
	h.key(Mod, ui.KeyE)
	if !slices.Equal(ran, []string{"second c"}) {
		t.Fatalf("⌘E on the card now focused ran %v, want c's own shortcut", ran)
	}
}

func TestAMenuThatShrankUnderItsChoiceChoosesItsLastRowOnceDrawn(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown)
	h.drawRefresh(deck, func() { deck.short = true })
	h.frame()
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"hide c"}) {
		t.Fatalf("Enter in a menu that lost the chosen row ran %v, want hide c, its last row", ran)
	}
}

func TestOpeningCardMenuUsesTheCardsTheStripShows(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	deck.refresh(func() { deck.gone["b"] = true })
	h.p.WidgetsChanged()
	h.p.routeKey(h.p.Top(), ui.KeyEvent{Key: ui.KeyK, Mods: Mod})
	if !h.p.actionsOpen || h.p.menuOwner != widgetMenuOwner+"b" ||
		len(h.p.menuSnapshot) == 0 || h.p.menuSnapshot[0].Title != "open b" {
		t.Fatalf("open = %v, owner = %q, actions = %v", h.p.actionsOpen, h.p.menuOwner, h.p.menuSnapshot)
	}
	h.frame()
	h.frame()
	if h.p.actionsOpen {
		t.Fatalf("drawing the refresh left the menu of %q open after its card went away", h.p.menuOwner)
	}
}

func TestOpeningCardMenuSkipsAStripThatEmptied(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.drawRefresh(deck, func() { deck.emptyFrom = deck.reads + 1 })
	h.tt.Key(Mod, ui.KeyK)
	if h.p.actionsOpen {
		t.Fatalf("⌘K on a strip that emptied opened the menu of %q, which the screen did not show chosen", h.p.menuOwner)
	}
}

func TestKeysInAnAutomaticallyClosedMenuDoNotReachThePage(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.emptyFrom = deck.reads + 1 })
	h.p.reconcileStrip()
	if !h.p.wantFocus {
		t.Fatal("focus must stay on the old field until the frame removes it")
	}
	if h.p.actionsOpen || !h.p.menuTextKey(ui.TextKey{Key: ui.KeyEnter}) || !h.p.menuTextKey(ui.TextKey{Key: ui.KeyA}) {
		t.Fatal("the menu must close and consume keys still sent to its field")
	}
	h.p.submitMenu()
	if len(ran) != 0 {
		t.Fatalf("ran %v after the menu closed", ran)
	}
}

func TestCommandDigitsReachThePageWhileNoCardHasTheKeyboard(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	root := stripRootWith(&ran, deck)
	root.Actions = func() []search.Action {
		return []search.Action{{Title: "page", Mods: Mod, Key: ui.Key1, Run: func(search.Host) { ran = append(ran, "page") }}}
	}
	h := newHarness(t, root, true)
	h.key(Mod, ui.Key1)
	h.key(ui.Ctrl, ui.KeyDown)
	deck.refresh(func() {})
	h.p.WidgetsChanged()
	h.p.routeKey(h.p.Top(), ui.KeyEvent{Key: ui.Key1, Mods: Mod})
	if !slices.Equal(ran, []string{"page", "page"}) {
		t.Fatalf("⌘1 with no card focused and on a stat card during a refresh ran %v, want the page's shortcut twice", ran)
	}
}

func TestEnterInTheMenuOfACardThatWentAwayRunsNothing(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	h.drawRefresh(deck, func() { deck.gone["b"] = true })
	h.p.runMenuAction(h.p.actChosen)
	if len(ran) != 0 || !h.p.actionsOpen {
		t.Fatalf("Enter in the menu of a card that went away ran %v, open %v; want nothing run and the replacement menu open", ran, h.p.actionsOpen)
	}
}
