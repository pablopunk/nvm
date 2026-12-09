package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// EmptyData is what an empty result list says: a title and a line on how to fix it.
)

type EmptyData struct {
	Title    string
	Subtitle string
}

// EmptyState centers a search glyph with the title and subtitle in the list area. Reserve it for an active
// list with no results; passive surfaces show nothing instead.
func EmptyState(d EmptyData) {
	k := Tokens()
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(Icon("search")).Style(s.FontSize(26), s.TextColor(k.Faint))
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d.Title).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(k.Strong))
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d.Subtitle).Style(s.FontSize(12), s.TextColor(k.Muted))
	})
}
