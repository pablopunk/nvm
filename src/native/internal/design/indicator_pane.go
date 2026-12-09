package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// IndicatorRadius keeps the native material and its content on the same outline.
)

const IndicatorRadius = 20

// IndicatorPane is a quiet floating surface for transient status, with space for its contact shadow.
func IndicatorPane(body func()) {
	c := ui.Current()
	k := Tokens()
	pane := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(IndicatorRadius), s.Overflow(s.Clip)).Role(ui.RoleStatus)
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if c.Vibrancy() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pane.Background(k.Surface.Alpha(0.08))
	} else {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		pane.Margin(3).Background(k.Bg.Alpha(0.94)).Border(1, k.EdgeSubtle).
			InsetShadow(0, 1, 0, 0, k.Hi).Shadow(0, 1, 3, 0, k.Lo)
	}
	pane.Children(body)
}
