package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Key radii: a menu's small key and a recorder's large key. They are named so that feature code never spells a radius.
const (
	KeycapRadius      = 5
	KeycapLargeRadius = 16
)

// KeycapLargeHeight is the side of a large key, which stands alone on a page and reads from across the room.
const KeycapLargeHeight = 84

// KeycapLarge draws a key at the size a recorder's centre stage gives it: a raised, rounded cap with the label in the
// strong ink. Use Keycap for a key set among text.
func KeycapLarge(label string) {
	k := Tokens()
	ui.Row().Style(s.MinWidth(KeycapLargeHeight), s.Height(KeycapLargeHeight), s.Padding(0, 22), s.Radius(KeycapLargeRadius), s.Background(k.Surface), s.BorderWidth(1), s.BorderColor(k.EdgeStrong), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 0, Spread: 0, Color: k.Hi, Inset: true}), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(40), s.FontWeight(500), s.TextColor(k.Strong), s.SingleLine(true))
	})
}
