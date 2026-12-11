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
// action menu lists, after the card's own. RowActions hold the action of each of Card.Rows, nil where a row has none;
// the palette shows the rows a page at a time.
type WidgetCard struct {
	Key         string
	Card        design.WidgetCardData
	Actions     []search.Action
	HostActions []search.Action
	RowActions  []*search.Action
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
			return
		}
		cards := strip.Cards()
		if len(cards) == 0 {
			return
		}
		ui.Row().Style(s.Gap(design.Inset), s.Margin(0, design.Inset, design.Inset)).Children(func() {
			for _, card := range cards {
				design.WidgetCard(p.drawnCard(card, frame))
			}
		})
	})
}

// drawnCard is card as the strip draws it now: ringed while it has the keyboard, its rows a page at a time, and each
// click running through the palette as Enter and the action menu do.
func (p *Palette) drawnCard(card WidgetCard, frame widgetStripFrame) design.WidgetCardData {
	d := card.Card
	d.Focused = frame.focus != "" && frame.focus == card.Key
	d.ShowNumbers = d.Focused && frame.numbers
	if len(card.Actions) > 0 {
		primary := card.Actions[0]
		d.OnClick = func() { p.RunAction(primary) }
	}
	page, pages := p.cardPage(card)
	d.Page, d.Pages = page+1, pages
	from, to := pageBounds(len(card.Card.Rows), page)
	d.Rows = make([]design.WidgetCardRow, 0, to-from)
	for i := from; i < to; i++ {
		row := card.Card.Rows[i]
		if i < len(card.RowActions) && card.RowActions[i] != nil {
			action := *card.RowActions[i]
			row.OnClick = func() { p.RunAction(action) }
		}
		d.Rows = append(d.Rows, row)
	}
	return d
}
