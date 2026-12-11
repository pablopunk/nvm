package palette

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/search"
)

// stripFocus is where the keyboard is on the root's widget strip. The search field keeps the keyboard throughout: the
// strip is a place the arrows move the choice to, as the rows are, so typing always lands in the field and no hidden
// control can hold the keyboard. focused is set while a card is chosen, key names it; below is set once the user went
// down from the strip into the rows, so ArrowUp on the first row goes back up to it. pages is the shown page of each
// list card that was flipped, and pagesVersion moves with it.
type stripFocus struct {
	focused      bool
	key          string
	at           int
	below        bool
	pages        map[string]int
	pagesVersion uint64
}

// stripShows reports whether the strip is under the field: at the root, with the field empty.
func (p *Palette) stripShows() bool {
	v := p.cur()
	return len(p.stack) == 1 && v.Widgets != nil && v.Body == nil && !v.HideInput && p.queryText() == ""
}

// stripCards are the cards the strip draws now, or nil when it does not show.
func (p *Palette) stripCards() []WidgetCard {
	if !p.stripShows() {
		return nil
	}
	return p.cur().Widgets.Cards()
}

// focusedCard is the card that has the keyboard. A card that went away hands the keyboard to the one now in its place;
// with no card left the field has it back.
func (p *Palette) focusedCard() (WidgetCard, bool) {
	if !p.strip.focused {
		return WidgetCard{}, false
	}
	cards := p.stripCards()
	if len(cards) == 0 {
		p.leaveStrip()
		return WidgetCard{}, false
	}
	for i, card := range cards {
		if card.Key == p.strip.key {
			p.strip.at = i
			return card, true
		}
	}
	p.strip.at = min(p.strip.at, len(cards)-1)
	p.strip.key = cards[p.strip.at].Key
	return cards[p.strip.at], true
}

func (p *Palette) focusCard(cards []WidgetCard, at int) {
	at = max(0, min(at, len(cards)-1))
	p.strip.focused, p.strip.at, p.strip.key, p.strip.below = true, at, cards[at].Key, false
}

// leaveStrip gives the choice back to the field and the rows.
func (p *Palette) leaveStrip() {
	p.strip.focused = false
}

// resetStrip forgets the strip's place, as a new summon, a pushed page and an edit of the field do.
func (p *Palette) resetStrip() {
	p.strip.focused, p.strip.below = false, false
}

// stripArrowKey moves the choice into, along and out of the strip with the arrows, and runs the focused card with
// Enter. It reports whether the strip used the key.
func (p *Palette) stripArrowKey(key ui.Key) bool {
	if p.actionsOpen {
		return false
	}
	if card, ok := p.focusedCard(); ok {
		switch key {
		case ui.KeyLeft, ui.KeyRight:
			delta := 1
			if key == ui.KeyLeft {
				delta = -1
			}
			p.focusCard(p.stripCards(), p.strip.at+delta)
		case ui.KeyUp:
			p.leaveStrip()
		case ui.KeyDown:
			p.leaveStrip()
			p.strip.below = true
			p.choose(0)
		case ui.KeyEnter:
			p.runCardAction(card.Actions, 0)
		default:
			return false
		}
		return true
	}
	return p.enterStrip(key)
}

// enterStrip moves the choice onto the strip: ArrowDown from the field before the keyboard went down into the rows,
// whichever row the pointer rests on, and ArrowUp from the first row after it did. A history walk keeps its arrows.
func (p *Palette) enterStrip(key ui.Key) bool {
	down := key == ui.KeyDown
	switch {
	case !down && key != ui.KeyUp, down == p.strip.below:
		return false
	case !down && !p.rootSelectionIsAtTop():
		return false
	}
	if h := p.rootHistory(); h != nil && h.Navigating() {
		return false
	}
	cards := p.stripCards()
	if len(cards) == 0 {
		return false
	}
	at := 0
	if !down {
		at = p.strip.at
	}
	p.focusCard(cards, at)
	return true
}

// stripEscape is Escape while a card has the keyboard: the field has it back and the palette stays.
func (p *Palette) stripEscape() bool {
	if _, ok := p.focusedCard(); !ok {
		return false
	}
	p.leaveStrip()
	return true
}

// stripShortcut runs the keys of the focused card: ⌘1 and ⌘2 run the actions of the rows on its page, ⌘⇧↑ and ⌘⇧↓
// flip its pages, and its actions' own shortcuts, the host's moves among them, run those actions.
func (p *Palette) stripShortcut(k ui.KeyEvent) bool {
	card, ok := p.focusedCard()
	if !ok {
		return false
	}
	if n := rowNumber(k); n > 0 {
		page, _ := p.cardPage(card)
		from, to := pageBounds(len(card.RowActions), page)
		if i := from + n - 1; i < to && card.RowActions[i] != nil {
			p.runAction(*card.RowActions[i])
		}
		return true
	}
	if k.Mods == Mod|ui.Shift && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) {
		delta := 1
		if k.Key == ui.KeyUp {
			delta = -1
		}
		p.flipPage(card, delta)
		return true
	}
	actions := card.Actions
	if p.actionsOpen && p.menuSource != nil {
		actions = p.menuSource
	}
	for i, a := range actions {
		if a.Key != 0 && is(k, a.Mods, a.Key) {
			p.runCardAction(actions, i)
			return true
		}
	}
	return false
}

// rowNumber is the row ⌘ and a digit names on a card's page, or 0 for another key.
func rowNumber(k ui.KeyEvent) int {
	if k.Mods != Mod || k.Key < ui.Key1 || k.Key >= ui.Key1+design.WidgetCardRows {
		return 0
	}
	return int(k.Key-ui.Key1) + 1
}

// runCardAction runs a focused card's action i as the palette runs a page's action, closing an open menu first.
func (p *Palette) runCardAction(actions []search.Action, i int) {
	if i < 0 || i >= len(actions) || actions[i].Run == nil || actions[i].Disabled != "" {
		return
	}
	if p.actionsOpen {
		p.closeActionMenu()
	}
	p.runAction(actions[i])
}

// cardPage is the page a card shows, counted from 0, and how many it has.
func (p *Palette) cardPage(card WidgetCard) (page, pages int) {
	pages = max(1, (len(card.Card.Rows)+design.WidgetCardRows-1)/design.WidgetCardRows)
	return min(p.strip.pages[card.Key], pages-1), pages
}

// flipPage shows the next or the previous page of a list card, stopping at either end.
func (p *Palette) flipPage(card WidgetCard, delta int) {
	page, pages := p.cardPage(card)
	next := max(0, min(page+delta, pages-1))
	if next == page {
		return
	}
	if p.strip.pages == nil {
		p.strip.pages = map[string]int{}
	}
	p.strip.pages[card.Key] = next
	p.strip.pagesVersion++
}

// pageBounds are the indexes of the rows on page, of rows in all.
func pageBounds(rows, page int) (from, to int) {
	from = min(page*design.WidgetCardRows, rows)
	return from, min(from+design.WidgetCardRows, rows)
}
