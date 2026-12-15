package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Pane draws the palette's window pane: a rounded, clipped, borderless column that holds body. With a system
// material (VibrancyGlass) the material shows through the pane's tint; without one the pane is the theme's paper or
// ink, slightly see-through where the compositor allows.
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
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Radius(PaneRadius), s.Overflow(s.Clip),
		s.When(c.Vibrancy().Get, s.Background(k.PaneTint)),
		s.When(withoutVibrancy(c), s.Background(k.Bg.Alpha(opacity))),
	).Children(body)
}

// withoutVibrancy reports whether the window shows no system material, so the pane draws its own fill.
func withoutVibrancy(c *ui.Context) func() bool {
	vibrancy := c.Vibrancy()
	return func() bool { return !vibrancy.Get() }
}
