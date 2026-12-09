package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// HintBar draws the key hints along the bottom edge of a window, right-aligned, as 1.x's window footer does: each
	// action's title, muted, with its key cap.
)

func HintBar(hints []KeyHint) {
	k := Tokens()
	ui.Row().Style(s.Padding(8, 4, 0, 4), s.Gap(14), s.Align(s.Center), s.Justify(s.End)).Children(func() {
		for _, hint := range hints {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(hint.Title).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
				Keycap(hint.Key)
			})
		}
	})
}
