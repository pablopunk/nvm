package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ChipData is a small raised label: an optional icon, an optional bold word, then an optional text.
type ChipData struct {
	Icon string
	Bold string
	Text string
}

// Chip draws a hint such as "Tab to ask AI": a lens pill with the label in the muted ink.
func Chip(d ChipData) {
	k := Tokens()
	chip := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Height(InnerHeight), s.Padding(0, 10), s.Radius(InnerRadius))
	Lens(chip, k).Children(func() {
		if d.Icon != "" {
			ui.Icon(Icon(d.Icon)).Style(s.FontSize(12), s.TextColor(k.Muted))
		}
		if d.Bold != "" {
			ui.Text(d.Bold).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.Muted))
		}
		if d.Text != "" {
			ui.Text(d.Text).Style(s.FontSize(12), s.TextColor(k.Muted))
		}
	})
}
