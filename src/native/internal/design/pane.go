package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Pane draws the palette's window pane: a rounded, clipped, borderless column that holds body. With a system
// material (VibrancyGlass) the material shows through; without one the pane is the theme's paper or ink, slightly
// see-through where the compositor allows. Either way the theme's tint lies over it.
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
		s.When(withoutVibrancy(c), s.Background(k.Bg.Alpha(opacity))),
	).Children(func() { paneTint(k, body) })
}

// paneTint lays the theme's tint over whatever glass is behind the pane, the system material or the pane's own fill.
func paneTint(k *TokenSet, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(k.PaneTint)).Children(body)
}

// withoutVibrancy reports whether the window shows no system material, so the pane draws its own fill.
func withoutVibrancy(c *ui.Context) func() bool {
	vibrancy := c.Vibrancy()
	return func() bool { return !vibrancy.Get() }
}
