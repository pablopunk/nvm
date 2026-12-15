package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// EmptyData is what an empty result list says: a title and a line on how to fix it.
type EmptyData struct {
	Title    string
	Subtitle string
}

// EmptyState centers a search glyph with the title and subtitle in the list area. Reserve it for an active
// list with no results; passive surfaces show nothing instead.
func EmptyState(d EmptyData) {
	k := Tokens()
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
		tile := ui.Row().Style(s.Width(2*PaneRadius), s.Height(2*PaneRadius), s.Radius(ControlRadius), s.Align(s.Center), s.Justify(s.Center))
		Lens(tile, k).Children(func() {
			ui.Icon(Icon("search")).Style(s.FontSize(22), s.TextColor(k.Accent))
		})
		ui.Box().Style(s.Height(InnerInset))
		ui.Text(d.Title).Style(s.FontSize(16), s.FontWeight(600), s.TextColor(k.Strong))
		ui.Text(d.Subtitle).Style(s.FontSize(13), s.TextColor(k.Muted))
	})
}
