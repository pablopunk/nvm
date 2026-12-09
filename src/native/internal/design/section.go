package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Section draws a list's group header: the small semibold label above a run of rows.
func Section(title string) {
	k := Tokens()
	ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.Padding(8, 10, 4, 10))
}
