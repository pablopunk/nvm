package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetNeedsUpdate is what the notice card says of an extension whose cards the host refused.
const WidgetNeedsUpdate = "This widget needs updating"

// widgetNotice is the host's card for an extension whose cards it refused: the extension's icon and title, and under
// them what is wrong, beside the mark that something needs attention. The action that fixes it is the card's own.
func widgetNotice(d WidgetCardData, k *TokenSet) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			if d.Icon != "" {
				ui.Icon(Icon(d.Icon)).Style(s.FontSize(16), s.TextColor(k.Secondary), s.NoShrink(true))
			}
			d.line("title", d.Title, fontMediaTitle, k.Strong)
		})
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Icon(Icon("circle-alert")).Style(s.FontSize(12), s.TextColor(widgetTint(d.Tone, k)), s.NoShrink(true))
			d.line("label", d.Label, fontStatLabel, k.Secondary)
		})
	})
}
