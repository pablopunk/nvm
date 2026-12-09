package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// UserBubble shows the user's message in a chat: right-aligned, in a lens pill.
func UserBubble(text string) {
	k := Tokens()
	ui.Row().Children(func() {
		ui.Spacer()
		bubble := ui.Text(text).Style(s.FontSize(13), s.TextColor(k.Strong), s.Padding(8, ControlPad), s.Radius(ControlRadius), s.MaxWidth(520))
		Lens(bubble, k)
	})
}
