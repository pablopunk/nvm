package palette

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// WidgetStrip is the row of glanceable cards under the root's search field, such as the weather, the track that plays
// and the day's next events. It shows while the field is empty. Cards reads the cards to draw; Version changes whenever
// they do, so the strip is drawn again only then.
type WidgetStrip struct {
	Cards   func() []design.WidgetCardData
	Version func() uint64
}

// widgetStripKey is what draws the strip anew: the version of its cards, or zero while the field holds text or there
// are no cards.
func (p *Palette) widgetStripKey(strip *WidgetStrip) uint64 {
	p.query.buffer.Edits()
	p.revision()
	if p.queryText() != "" {
		return 0
	}
	return strip.Version()
}

// widgetStrip draws v's widget strip while it has cards and the field is empty.
func (p *Palette) widgetStrip(v *View) {
	if v.Widgets == nil {
		return
	}
	strip := v.Widgets
	ui.DynamicOn(func() uint64 { return p.widgetStripKey(strip) }, func(version uint64) {
		if version == 0 {
			return
		}
		cards := strip.Cards()
		if len(cards) == 0 {
			return
		}
		ui.Row().Style(s.Gap(design.Inset), s.Margin(0, design.Inset, design.Inset)).Children(func() {
			for _, card := range cards {
				design.WidgetCard(card)
			}
		})
	})
}
