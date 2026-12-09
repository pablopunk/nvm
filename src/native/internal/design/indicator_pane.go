package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IndicatorRadius keeps the native material and its content on the same outline.
const IndicatorRadius = 20

// IndicatorPane is a quiet floating surface for transient status, with space for its contact shadow.
func IndicatorPane(body func()) {
	c := ui.Current()
	k := Tokens()
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Radius(IndicatorRadius), s.Overflow(s.Clip),
		s.When(c.Vibrancy().Get, s.Background(k.Surface.Alpha(0.08))),
		s.When(withoutVibrancy(c), s.Margin(3), s.Background(k.Bg.Alpha(0.94)), edge(k.EdgeSubtle), litDrop(k.Hi, 3, k.Lo)),
	).Role(ui.RoleStatus).Children(body)
}
