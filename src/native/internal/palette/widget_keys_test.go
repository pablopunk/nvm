package palette

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/search"
)

// stripDeck changes the cards of a stripRoot: gone cards are left out, displayOnly adds card d, which has no action of
// its own, renamed gives card b "play b" in place of "open b", preview puts a menu-only "preview a" before "open a",
// and from the read numbered emptyFrom on (counting from 1, 0 never) there are no cards at all.
type stripDeck struct {
	gone        map[string]bool
	displayOnly bool
	renamed     bool
	retargeted  bool
	preview     bool
	short       bool
	reads       int
	emptyFrom   int
	version     uint64
}

// refresh publishes a new version of the deck's cards, as the strip's host does after a render.
func (d *stripDeck) refresh(change func()) {
	change()
	d.version++
}

// stripRoot is a root with rows Alpha and Beta and a strip of cards a, b and c. Running anything records it in ran.
// Card c is a list of five rows, each with an action, and has a second action bound to ⌘E. Every card has the host's
// "hide <key>".
func stripRoot(ran *[]string) *View {
	return stripRootWith(ran, &stripDeck{})
}

func stripRootWith(ran *[]string, deck *stripDeck) *View {
	root := rowsView("Root", ran, "Alpha", "Beta")
	record := func(name string) search.Action {
		return search.Action{Title: name, Dismiss: search.DismissNever, Run: func(search.Host) { *ran = append(*ran, name) }}
	}
	cards := func() []WidgetCard {
		deck.reads++
		if deck.emptyFrom > 0 && deck.reads >= deck.emptyFrom {
			return nil
		}
		list := WidgetCard{Key: "c", Card: design.WidgetCardData{Kind: design.WidgetList, Header: "Today"}, Actions: []search.Action{record("open c")}}
		second := record("second c")
		second.Mods, second.Key = Mod, ui.KeyE
		if !deck.short {
			list.Actions = append(list.Actions, second)
		}
		for i := range 7 {
			list.Card.Items = append(list.Card.Items, design.WidgetCardItem{Title: fmt.Sprintf("row %d", i+1)})
			action := record(fmt.Sprintf("row %d", i+1))
			list.ItemActions = append(list.ItemActions, &action)
		}
		a, b := []search.Action{record("open a")}, record("open b")
		if deck.preview {
			preview := record("preview a")
			preview.MenuOnly = true
			a = append([]search.Action{preview}, a...)
		}
		if deck.renamed {
			b = record("play b")
		}
		b.Payload = "first"
		if deck.retargeted {
			b.Payload = "second"
		}
		all := []WidgetCard{
			{Key: "a", Card: design.WidgetCardData{Kind: design.WidgetStat, Value: "15°", Label: "Fixture City"}, Actions: a},
			{Key: "b", Card: design.WidgetCardData{Kind: design.WidgetMedia, Title: "Track"}, Actions: []search.Action{b}},
			list,
		}
		if deck.displayOnly {
			all = append(all, WidgetCard{Key: "d", Card: design.WidgetCardData{Kind: design.WidgetStat, Value: "9%", Label: "Weekly"}})
		}
		var shown []WidgetCard
		for _, card := range all {
			if !deck.gone[card.Key] {
				card.HostActions = []search.Action{record("hide " + card.Key)}
				shown = append(shown, card)
			}
		}
		return shown
	}
	root.Widgets = &WidgetStrip{Cards: cards, Version: func() uint64 { return 1 + deck.version }}
	return root
}

func (h *harness) focusedCardKey() string {
	if card, ok := h.p.focusedCard(); ok {
		return card.Key
	}
	return ""
}

func TestControlArrowDownFocusesTheFirstCardAndTheArrowsMoveAlongTheStrip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	if got := h.focusedCardKey(); got != "a" {
		t.Fatalf("Control-ArrowDown from the field focused %q, want a", got)
	}
	if h.p.chosenListKey() != "" {
		t.Fatal("a row still draws chosen while a card has the keyboard")
	}
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	if got := h.focusedCardKey(); got != "c" {
		t.Fatalf("ArrowRight past the end focused %q, want c", got)
	}
	h.key(0, ui.KeyLeft)
	if got := h.focusedCardKey(); got != "b" {
		t.Fatalf("ArrowLeft focused %q, want b", got)
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"open b"}) {
		t.Fatalf("Enter ran %v, want the focused card's first action", ran)
	}
}

// TestThePlainArrowsMoveThroughTheRowsAndNeverReachTheStrip checks the first row, chosen as the palette opens, moves
// down with ArrowDown and up with ArrowUp, and neither arrow enters the cards above the rows.
func TestThePlainArrowsMoveThroughTheRowsAndNeverReachTheStrip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(0, ui.KeyDown)
	if h.p.strip.focused || h.chosenTitle() != "Beta" {
		t.Fatalf("ArrowDown from the first row: focused=%v chosen=%q, want Beta", h.p.strip.focused, h.chosenTitle())
	}
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyUp)
	if h.p.strip.focused || h.chosenTitle() != "Alpha" {
		t.Fatalf("ArrowUp past the first row: focused=%v chosen=%q, want Alpha and no card", h.p.strip.focused, h.chosenTitle())
	}
}

func TestArrowUpEscapeAndControlArrowDownGiveTheRowsBack(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyUp)
	if h.p.strip.focused {
		t.Fatal("ArrowUp left the keyboard on the strip")
	}
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyEscape)
	if h.p.strip.focused || !h.win.visible {
		t.Fatalf("Escape on a card: focused=%v visible=%v, want the field back and the palette open", h.p.strip.focused, h.win.visible)
	}
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyDown)
	if h.p.strip.focused || h.chosenTitle() != "Alpha" {
		t.Fatalf("ArrowDown off the strip: focused=%v chosen=%q, want the first row", h.p.strip.focused, h.chosenTitle())
	}
	h.key(0, ui.KeyDown)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(ui.Ctrl, ui.KeyDown)
	if h.p.strip.focused || h.chosenTitle() != "Alpha" {
		t.Fatalf("Control-ArrowDown on a card: focused=%v chosen=%q, want the first row", h.p.strip.focused, h.chosenTitle())
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"Alpha"}) {
		t.Fatalf("ran %v", ran)
	}
}

func TestTypingOnACardTypesInTheFieldAndHidesTheStrip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(0, ui.KeyDown)
	h.typeText("al")
	if h.p.Query() != "al" || h.p.strip.focused {
		t.Fatalf("query %q focused %v, want the text in the field and no card focused", h.p.Query(), h.p.strip.focused)
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"Alpha"}) {
		t.Fatalf("Enter after typing ran %v, want the row", ran)
	}
}

func TestCommandKListsTheFocusedCardsActionsAndEscapeKeepsTheCard(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.KeyK)
	if !h.p.actionsOpen {
		t.Fatal("Command-K did not open the card's actions")
	}
	var titles []string
	for _, a := range h.p.filteredMenuActions() {
		titles = append(titles, a.Title)
	}
	if !slices.Equal(titles, []string{"open c", "second c", "hide c"}) {
		t.Fatalf("menu lists %v", titles)
	}
	h.key(0, ui.KeyEscape)
	if h.p.actionsOpen || h.focusedCardKey() != "c" {
		t.Fatalf("Escape in the menu: open=%v card=%q, want the menu closed and the card kept", h.p.actionsOpen, h.focusedCardKey())
	}
	h.key(Mod, ui.KeyK)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"second c"}) {
		t.Fatalf("the menu ran %v, want the card's second action", ran)
	}
	h.key(Mod, ui.KeyE)
	if !slices.Equal(ran, []string{"second c", "second c"}) {
		t.Fatalf("the card's shortcut ran %v", ran)
	}
}

func TestCommandNumbersRunRowsAndPagesFlip(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.key(Mod, ui.Key2)
	h.key(Mod|ui.Shift, ui.KeyDown)
	h.key(Mod, ui.Key1)
	h.key(Mod, ui.Key3)
	h.key(Mod|ui.Shift, ui.KeyDown)
	h.key(Mod|ui.Shift, ui.KeyDown)
	h.key(Mod, ui.Key1)
	h.key(Mod, ui.Key2)
	h.key(Mod|ui.Shift, ui.KeyUp)
	h.key(Mod, ui.Key2)
	if want := []string{"row 2", "row 4", "row 6", "row 7", "row 5"}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	card, _ := h.p.focusedCard()
	d := h.p.drawnCard(card, "c", false)
	if d.Page != 2 || d.Pages != 3 || len(d.Items) != 3 || !d.Focused {
		t.Fatalf("drawn page %d of %d with %d items, focused %v", d.Page, d.Pages, len(d.Items), d.Focused)
	}
}

func TestStripFocusDoesNotSurviveANewSummonOrAPushedPage(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(0, ui.KeyDown)
	h.p.Push(rowsView("Sub", &ran, "Gamma"))
	h.frame()
	if h.p.strip.focused {
		t.Fatal("a pushed page kept the strip's focus")
	}
	h.p.Pop()
	h.key(0, ui.KeyDown)
	h.p.Hide()
	h.p.Show()
	h.frame()
	if h.p.strip.focused {
		t.Fatal("a new summon kept the strip's focus")
	}
	h.key(0, ui.KeyEnter)
	if !slices.Equal(ran, []string{"Alpha"}) {
		t.Fatalf("Enter after the summon ran %v, want the first row", ran)
	}
}

func TestFooterSaysWhatEnterRunsOnTheFocusedCard(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.key(ui.Ctrl, ui.KeyDown)
	h.key(0, ui.KeyRight)
	look := h.p.footerLook(h.p.Top())
	if !look.hasPrimary || look.primary.Title != "open b" || !look.secondaryOpensActions {
		t.Fatalf("footer = %+v, want the card's action and Actions", look)
	}
}

func TestControlArrowDownReachesTheStripWhereverThePointerRests(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	h.p.choosePointed(1)
	h.key(ui.Ctrl, ui.KeyDown)
	if got := h.focusedCardKey(); got != "a" {
		t.Fatalf("Control-ArrowDown with the pointer on a row focused %q, want the first card", got)
	}
}

func TestACardWithoutItsOwnActionRunsNothingOnEnterOrClick(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRootWith(&ran, &stripDeck{displayOnly: true}), true)
	h.key(ui.Ctrl, ui.KeyDown)
	for range 3 {
		h.key(0, ui.KeyRight)
	}
	card, ok := h.p.focusedCard()
	if !ok || card.Key != "d" {
		t.Fatalf("focused %q, want d", card.Key)
	}
	h.key(0, ui.KeyEnter)
	if len(ran) != 0 {
		t.Fatalf("Enter on a card without an action ran %v; the host's actions must not be its primary", ran)
	}
	if d := h.p.drawnCard(card, "d", false); d.OnClick != nil {
		t.Fatal("a card without an action of its own is clickable")
	}
	look := h.p.footerLook(h.p.Top())
	if look.hasPrimary || !look.secondaryOpensActions {
		t.Fatalf("footer = %+v, want no Enter hint and Actions", look)
	}
	h.key(Mod, ui.KeyK)
	if got := h.p.filteredMenuActions(); len(got) != 1 || got[0].Title != "hide d" {
		t.Fatalf("menu lists %+v, want the host's action alone", got)
	}
}
