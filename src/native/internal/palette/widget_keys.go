package palette

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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

// shownStrip are the cards the strip last drew and their version. The keys act on them, so a refresh reaches the
// keyboard only as it reaches the screen, while the user's own moves act at once. A new summon keeps them: they are
// what the screen still shows.
type shownStrip struct {
	cards   []WidgetCard
	version uint64
}

// stripShows reports whether the strip is under the field: at the root, with the field empty.
func (p *Palette) stripShows() bool {
	v := p.cur()
	return len(p.stack) == 1 && v.Widgets != nil && v.Body == nil && !v.HideInput && p.queryText() == ""
}

// stripCards are the cards the strip shows: the ones it last drew, or nil when it does not show.
func (p *Palette) stripCards() []WidgetCard {
	if !p.stripShows() {
		return nil
	}
	return p.shownStrip.cards
}

// showStripCards makes cards, the strip's cards at version as it draws them now, the ones the keys act on. When a
// refresh changed them, the keyboard follows right after the frame, as reconcileStrip hands it on.
func (p *Palette) showStripCards(cards []WidgetCard, version uint64) {
	p.shownStrip.cards = cards
	if version == p.shownStrip.version {
		return
	}
	p.shownStrip.version = version
	if p.strip.focused && p.win != nil {
		p.post(p.reconcileStrip)
	}
}

// stripFocusIn is the key of the card that has the keyboard among cards: the focused one, or the one now in its place
// when it went away, as reconcileStrip hands the keyboard on. The strip rings the same card the keys act on.
func (p *Palette) stripFocusIn(cards []WidgetCard) string {
	if !p.strip.focused || len(cards) == 0 {
		return ""
	}
	if slices.ContainsFunc(cards, func(card WidgetCard) bool { return card.Key == p.strip.key }) {
		return p.strip.key
	}
	return cards[max(0, min(p.strip.at, len(cards)-1))].Key
}

// focusedCard is the card that has the keyboard, read without changing anything, so a frame may ask. It is the card the
// strip rings: in place of one that went away, the one now there, before reconcileStrip records it.
func (p *Palette) focusedCard() (WidgetCard, bool) {
	cards := p.stripCards()
	key := p.stripFocusIn(cards)
	for _, card := range cards {
		if key != "" && card.Key == key {
			return card, true
		}
	}
	return WidgetCard{}, false
}

// WidgetsChanged draws the strip's new cards. The keys follow them as they are drawn (showStripCards).
func (p *Palette) WidgetsChanged() {
	p.Redraw()
}

// reconcileStrip keeps the strip's focus on a card that exists. A card that went away hands the keyboard to the one
// now in its place, or with none left to the field. An open menu closes with its card, as a row's does, and stays open
// only on a card that is still there.
func (p *Palette) reconcileStrip() {
	if !p.strip.focused {
		return
	}
	cards := p.stripCards()
	at := slices.IndexFunc(cards, func(card WidgetCard) bool { return card.Key == p.strip.key })
	if at >= 0 {
		p.strip.at = at
	} else {
		// The menu of a card that went away closes, unless the user already opened it on the card now in its place.
		if p.actionsOpen && p.menuOwner != widgetMenuOwner+p.stripFocusIn(cards) {
			p.invalidateActionMenu()
		}
		p.focusCard(cards, p.strip.at)
	}
	if p.actionsOpen {
		// The choice stays where it was: one past the end of a shorter menu chooses nothing, so Enter runs nothing the
		// menu did not show chosen.
		card := cards[p.strip.at]
		p.menuOwner = widgetMenuOwner + card.Key
		p.buildMenuFrom(card.menuActions())
	}
}

// primary is what a click and Enter run on a card: its first own action that is not menu-only, as a row's default
// action is. A card without one runs nothing.
func (c WidgetCard) primary() (search.Action, bool) {
	return search.Item{Actions: c.Actions}.DefaultAction()
}

// menuActions are what Command-K lists for a card: its own actions, then the host's.
func (c WidgetCard) menuActions() []search.Action {
	return append(slices.Clip(c.Actions), c.HostActions...)
}

// focusCard gives the keyboard to card at of cards, clamped to them; with no cards the field keeps it.
func (p *Palette) focusCard(cards []WidgetCard, at int) {
	if len(cards) == 0 {
		p.leaveStrip()
		return
	}
	at = max(0, min(at, len(cards)-1))
	p.strip.focused, p.strip.at, p.strip.key, p.strip.below = true, at, cards[at].Key, false
}

// openCardMenu gives the keyboard to the card of key and opens its action menu, in place of any menu already open, as
// a right-click on it asks.
func (p *Palette) openCardMenu(key string) {
	cards := p.stripCards()
	at := slices.IndexFunc(cards, func(card WidgetCard) bool { return card.Key == key })
	if at < 0 {
		return
	}
	if p.actionsOpen {
		p.resetActionMenu()
	}
	p.focusCard(cards, at)
	p.openActionMenu(0)
	p.touch()
}

// leaveStrip gives the choice back to the field and the rows.
func (p *Palette) leaveStrip() {
	p.strip.focused = false
}

// resetStrip forgets the strip's place, as a new summon, a pushed page and an edit of the field do.
func (p *Palette) resetStrip() {
	p.strip.focused, p.strip.below = false, false
}

// stripArrowKey moves the choice into, along and out of the strip with the arrows, and runs the focused card's own
// first action with Enter. It reports whether the strip used the key.
func (p *Palette) stripArrowKey(key ui.Key) bool {
	if p.actionsOpen {
		return false
	}
	if !p.strip.focused {
		return p.enterStrip(key)
	}
	cards := p.stripCards()
	focus := p.stripFocusIn(cards)
	at := slices.IndexFunc(cards, func(card WidgetCard) bool { return focus != "" && card.Key == focus })
	switch key {
	case ui.KeyLeft, ui.KeyRight:
		delta := 1
		if key == ui.KeyLeft {
			delta = -1
		}
		if at >= 0 {
			p.focusCard(cards, at+delta)
		}
	case ui.KeyUp:
		p.leaveStrip()
	case ui.KeyDown:
		p.leaveStrip()
		p.strip.below = true
		p.choose(0)
	case ui.KeyEnter:
		if at >= 0 {
			p.runCardPrimary(cards[at])
		}
	default:
		return false
	}
	return true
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
	if !p.strip.focused {
		return false
	}
	p.leaveStrip()
	return true
}

// stripShortcut runs the keys of the focused card. With its action menu open only the shortcuts of the actions the
// menu lists run, as for a row. Otherwise ⌘1 to ⌘3 run the actions of the items on a list card's page, ⌘⇧↑ and ⌘⇧↓ flip
// its pages, and the shortcuts of its actions run them.
func (p *Palette) stripShortcut(k ui.KeyEvent) bool {
	if p.actionsOpen {
		// Before the redraw of a menu a refresh moved to another card, a shortcut runs nothing.
		if p.menuDrawnOwner != p.menuOwner {
			return true
		}
		return p.runListedShortcut(p.widgetMenuSeen(), k)
	}
	card, ok := p.focusedCard()
	if !ok {
		return false
	}
	if action := p.rowShortcutAction(card, k); action != nil {
		p.runAction(*action)
		return true
	}
	if k.Mods == Mod|ui.Shift && (k.Key == ui.KeyUp || k.Key == ui.KeyDown) && len(card.Card.Items) > api.WidgetPageRows {
		delta := 1
		if k.Key == ui.KeyUp {
			delta = -1
		}
		p.flipPage(card, delta)
		return true
	}
	return p.runListedShortcut(card.menuActions(), k)
}

// runListedShortcut runs the action of actions whose shortcut k is, and reports whether one ran.
func (p *Palette) runListedShortcut(actions []search.Action, k ui.KeyEvent) bool {
	for i, a := range actions {
		if a.Key != 0 && is(k, a.Mods, a.Key) {
			if !p.actionsOpen || p.cardMenuStillOffers(a) {
				p.runCardAction(actions, i)
			}
			return true
		}
	}
	return false
}

// rowShortcutAction is the action of the row on the card's shown page that ⌘ and its number names, or nil when that
// row has none, so the key goes on to the page.
func (p *Palette) rowShortcutAction(card WidgetCard, k ui.KeyEvent) *search.Action {
	n := rowNumber(k)
	if n == 0 {
		return nil
	}
	page, _ := p.cardPage(card)
	from, to := pageBounds(len(card.ItemActions), page)
	if i := from + n - 1; i < to {
		return card.ItemActions[i]
	}
	return nil
}

// runCardPrimary runs a card's primary action, when it has one.
func (p *Palette) runCardPrimary(card WidgetCard) {
	if action, ok := card.primary(); ok {
		p.runCardAction([]search.Action{action}, 0)
	}
}

// cardMenuStillOffers reports whether the open menu of a widget card still offers action on the cards the strip shows:
// the card the strip rings is the menu's own, and it still has the action. A menu whose card was replaced is another
// menu, and a card whose actions changed no longer offers one it dropped. An action is the same only with the same
// title and payload: "Join meeting" retargeted to another meeting is not.
func (p *Palette) cardMenuStillOffers(action search.Action) bool {
	card, ok := p.focusedCard()
	return ok && p.actionsOpen && p.menuOwner == widgetMenuOwner+card.Key && slices.ContainsFunc(card.menuActions(), func(a search.Action) bool {
		return a.Title == action.Title && a.Payload == action.Payload
	})
}

// rowNumber is the row ⌘ and a digit names on a card's page, or 0 for another key.
func rowNumber(k ui.KeyEvent) int {
	if k.Mods != Mod || k.Key < ui.Key1 || k.Key >= ui.Key1+api.WidgetPageRows {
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
	pages = max(1, (len(card.Card.Items)+api.WidgetPageRows-1)/api.WidgetPageRows)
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
	from = min(page*api.WidgetPageRows, rows)
	return from, min(from+api.WidgetPageRows, rows)
}
