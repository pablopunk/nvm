package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Section draws a list's group header: the small semibold label above a run of rows.
)

func Section(title string) {
	k := Tokens()
	// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.Padding(8, 10, 4, 10))
}
