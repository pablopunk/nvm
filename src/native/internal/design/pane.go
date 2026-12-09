package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Pane draws the palette's window pane: a rounded, clipped, borderless column that holds body. With a system
	// material (VibrancyGlass) the pane has no fill and the material shows through; without one the pane is the
	// theme's paper or ink, slightly see-through where the compositor allows.
)

func Pane(body func()) {
	pane(0.96, body)
}

// PalettePane is the translucent surface for the full palette window.
func PalettePane(body func()) {
	pane(0.75, body)
}

func pane(opacity float32, body func()) {
	c := ui.Current()
	k := Tokens()
	pane := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(PaneRadius), s.Overflow(s.Clip))
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if !c.Vibrancy() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pane.Background(k.Bg.Alpha(opacity))
	}
	pane.Children(body)
}
