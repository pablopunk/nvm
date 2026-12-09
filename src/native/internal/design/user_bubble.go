package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// UserBubble shows the user's message in a chat: right-aligned, in a lens pill.
)

func UserBubble(text string) {
	k := Tokens()
	ui.Row().Children(func() {
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bubble := ui.Text(text).Style(s.FontSize(13), s.TextColor(k.Strong), s.Padding(8, ControlPad), s.Radius(ControlRadius), s.MaxWidth(520))
		Lens(bubble, k)
	})
}
