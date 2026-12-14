package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Section draws a list's group header: the small semibold label above a run of rows.
func Section(title string) {
	k := Tokens()
	ui.Row().Style(s.Align(s.Center), s.Gap(Inset), s.Padding(Inset, Inset, InnerInset, Inset)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Secondary))
		ui.Box().Style(s.Grow(1), s.Height(1), s.Background(k.Hairline))
	})
}
