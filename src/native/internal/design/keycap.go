package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Keycap draws a key as a small rounded cap, as macOS menus and Raycast do. The label is already spelled for
	// the platform (⌘ or Ctrl), so the caller passes it through its shortcut label.
)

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
	// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	e.Background(ink.Alpha(0.12)).Border(1, ink.Alpha(0.2)).InsetShadow(0, 1, 0, 0, k.KeyHi).
		Shadow(0, 1, 1.5, 0, ink.Alpha(0.3)).Center().Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(ink), s.SingleLine(true))
	})
}
