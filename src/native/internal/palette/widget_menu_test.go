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
	h.key(0, ui.KeyDown)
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

func TestTheMenuClosesWhenItsCardGoesAway(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.gone["b"] = true
	h.p.WidgetsChanged()
	h.frame()
	if h.p.actionsOpen {
		t.Fatal("the menu of a card that went away stayed open")
	}
	if got := h.focusedCardKey(); got != "c" {
		t.Fatalf("the keyboard went to %q, want the card now in b's place", got)
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open c"}) {
		t.Fatalf("Enter ran %v, want the card now focused", ran)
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

func TestEnterInTheMenuOfACardThatWentAwayRunsNothing(t *testing.T) {
	var ran []string
	deck := &stripDeck{gone: map[string]bool{}}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.gone["b"] = true
	h.key(0, ui.KeyEnter)
	if len(ran) != 0 || h.p.actionsOpen {
		t.Fatalf("Enter in the menu of a card that went away ran %v, open %v; want nothing run and the menu closed", ran, h.p.actionsOpen)
	}
}

func TestEnterInTheMenuRunsNothingTheCardNoLongerOffers(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.renamed = true
	h.key(0, ui.KeyEnter)
	if len(ran) != 0 {
		t.Fatalf("Enter ran %v, an action the menu never showed", ran)
	}
}

func TestEnterInTheMenuRunsNothingTheCardRetargeted(t *testing.T) {
	var ran []string
	deck := &stripDeck{}
	h := newHarness(t, stripRootWith(&ran, deck), true)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	deck.retargeted = true
	h.key(0, ui.KeyEnter)
	if len(ran) != 0 {
		t.Fatalf("Enter ran %v, the old target of an action the card now points elsewhere", ran)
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
	h.key(0, ui.KeyDown)
	card, _ := h.p.focusedCard()
	if look := h.p.footerLook(h.p.Top()); look.primary.Title != "open a" {
		t.Fatalf("footer says Enter runs %q, want open a", look.primary.Title)
	}
	h.p.drawnCard(card, widgetStripFrame{focus: "a"}).OnClick()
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
