package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keycap draws a key as a small rounded cap, as macOS menus and Raycast do. The label is already spelled for
// the platform (⌘ or Ctrl), so the caller passes it through its shortcut label.
func Keycap(label string) {
	k := Tokens()
	ink := k.Muted
	face := ui.Row().Style(s.Padding(1, 6), s.Radius(KeycapRadius), s.Background(ink.Alpha(0.12)), edge(ink.Alpha(0.2)), litDrop(k.KeyHi, 1.5, ink.Alpha(0.3)))
	keycapFace(face, label, ink)
}

// footerKeycap is a key cap inside a footer button: fully rounded, so it nests in the button's curve, in the button's ink.
func footerKeycap(label string, ink s.Color) {
	k := Tokens()
	face := ui.Row().Style(s.Height(KeyHeight), s.MinWidth(KeyHeight), s.Padding(0, 5), s.Radius(KeyRadius),
		s.Background(k.Fill), edge(k.LensEdge), litDrop(k.KeyHi, 1.5, k.LensLo))
	keycapFace(face, label, ink)
}

func keycapFace(e ui.Element, label string, ink s.Color) {
	e.Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(ink), s.SingleLine(true))
	})
}
