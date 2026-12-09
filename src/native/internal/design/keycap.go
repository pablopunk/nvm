package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keycap draws a key as a small rounded cap, as macOS menus and Raycast do. The label is already spelled for
// the platform (⌘ or Ctrl), so the caller passes it through its shortcut label.
func Keycap(label string) {
	keycapFace(ui.Row().Style(s.Padding(1, 6), s.Radius(KeycapRadius)), label, Tokens().Muted)
}

// footerKeycap is a key cap inside a footer button: fully rounded, so it nests in the button's curve, in the button's ink.
func footerKeycap(label string, ink s.Color) {
	face := ui.Row().Style(s.Height(KeyHeight), s.MinWidth(KeyHeight), s.Padding(0, 5), s.Radius(KeyRadius))
	keycapFace(face, label, ink)
}

// keycapFace raises a key cap out of the control it sits on. It has no surface of its own: its plate, edge and drop are
// the ink of that control at alpha and its glyph the ink itself, so it reads on a lens, on gold glass and on ink alike.
func keycapFace(e ui.Element, label string, ink s.Color) {
	k := Tokens()
	e.Style(s.Background(ink.Alpha(0.12)), edge(ink.Alpha(0.2)), litDrop(k.KeyHi, 1.5, ink.Alpha(0.3)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(ink), s.SingleLine(true))
	})
}
