package palette

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/search"
)

// WidgetStrip is the row of glanceable cards under the root's search field, such as the weather, the track that plays
// and the day's next events. It shows while the field is empty. Cards reads the cards to draw; Version changes whenever
// they do, so the strip is drawn again only then.
type WidgetStrip struct {
	Cards   func() []WidgetCard
	Version func() uint64
}

// WidgetCard is one card of the strip: what it draws and what it does. Key is stable across renders, so the keyboard
// stays on a card whose content changes. Actions are the card's own, the first being what a click and Enter run; a
// card without one has no click and no Enter. HostActions are the host's on the card (move, hide), which only the
// action menu lists, after the card's own. ItemActions hold the action of each of Card.Items, nil where an item has
// none; the palette shows a list's items a page at a time.
type WidgetCard struct {
	Key         string
	Card        design.WidgetCardData
	Actions     []search.Action
	HostActions []search.Action
	ItemActions []*search.Action
}

// widgetStripFrame is what draws the strip anew: the version of its cards, and the keyboard's place on them. A zero
// version means no strip: the field holds text or there are no cards.
type widgetStripFrame struct {
	version uint64
	focus   string
	pages   uint64
	numbers bool
}

// widgetStripKey reads the modifiers through c, the window the strip is drawn in, so holding ⌘ redraws it.
func (p *Palette) widgetStripKey(c *ui.Context, strip *WidgetStrip) widgetStripFrame {
	p.query.buffer.Edits()
	p.revision()
	if p.queryText() != "" {
		return widgetStripFrame{}
	}
	frame := widgetStripFrame{version: strip.Version(), pages: p.strip.pagesVersion}
	if p.strip.focused {
		frame.focus = p.strip.key
		frame.numbers = !p.actionsOpen && c.Modifiers()&Mod != 0
	}
	return frame
}

// widgetStrip draws v's widget strip while it has cards and the field is empty.
func (p *Palette) widgetStrip(v *View) {
	if v.Widgets == nil {
		return
	}
	strip, c := v.Widgets, ui.Current()
	ui.DynamicOn(func() widgetStripFrame { return p.widgetStripKey(c, strip) }, func(frame widgetStripFrame) {
		if frame.version == 0 {
			// The cards stay what the keys act on: clearing the field shows them again before the next frame does.
			return
		}
		cards := strip.Cards()
		p.showStripCards(cards, frame.version)
		if len(cards) == 0 {
			return
		}
		focus := p.stripFocusIn(cards)
		drawn := make([]design.WidgetCardData, len(cards))
		for i, card := range cards {
			drawn[i] = p.drawnCard(card, focus, frame.numbers)
		}
		ui.Column().Style(s.Margin(0, design.Inset, design.Inset)).Children(func() { design.WidgetStrip(drawn) })
	})
}

// drawnCard is card as the strip draws it now: ringed while it has the keyboard, its items a page at a time, and each
// click running through the palette as Enter and the action menu do.
func (p *Palette) drawnCard(card WidgetCard, focus string, numbers bool) design.WidgetCardData {
	d := card.Card
	d.Focused = focus != "" && focus == card.Key
	d.ShowNumbers = d.Focused && numbers
	if primary, ok := card.primary(); ok {
		d.OnClick = func() { p.RunAction(primary) }
	}
	d.OnSecondaryClick = func() { p.openCardMenu(card.Key) }
	page, pages := p.cardPage(card)
	d.Page, d.Pages = page+1, pages
	from, to := pageBounds(len(card.Card.Items), page)
	d.Items = make([]design.WidgetCardItem, 0, to-from)
	for i := from; i < to; i++ {
		item := card.Card.Items[i]
		if i < len(card.ItemActions) && card.ItemActions[i] != nil {
			action := *card.ItemActions[i]
			item.OnClick = func() { p.RunAction(action) }
		}
		d.Items = append(d.Items, item)
	}
	return d
}
