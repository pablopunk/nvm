package design

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Lens gives a control the lens glass: the material every pill, field and bubble on the pane shares.
func Lens(e ui.Element, k *TokenSet) ui.Element {
	return e.Style(s.Background(k.Lens), edge(k.LensEdge), litDrop(k.LensHi, 3, k.LensLo))
}

// GoldGlass gives the one action Enter runs the lens tinted gold.
func GoldGlass(e ui.Element, k *TokenSet) ui.Element {
	return e.Style(goldGlassStyle(k))
}

func goldGlassStyle(k *TokenSet) s.Attr {
	return s.Of(s.Background(k.GoldGlass), edge(k.GoldGlassEdge), litDrop(k.LensHi, 2, k.LensLo))
}

// InnerPill gives a control nested in a group pill, such as a select, its plate of ink at alpha.
func InnerPill(e ui.Element, k *TokenSet) ui.Element {
	return e.Style(s.Background(k.Fill), edge(k.LensEdge), s.Shadow(s.BoxShadow{Y: 1, Color: k.LensHi, Inset: true}))
}

// FloatingLens is the lens for a control that floats over content, such as a footer group: the platform's glass blurs
// what scrolls under it, tinted as the lens, so rows never read through it.
func FloatingLens(e ui.Element, k *TokenSet) ui.Element {
	return e.Material(glass.Glass{Tint: k.FloatingTint}).Style(edge(k.LensEdge), litDrop(k.LensHi, 3, k.LensLo))
}

// edge is the one-DIP border every raised surface wears.
func edge(col s.Color) s.Attr { return s.Of(s.BorderWidth(1), s.BorderColor(col)) }

// litDrop is a surface's lit top edge, inside, and its soft drop shadow of the given blur, outside.
func litDrop(lit s.Color, blur float32, drop s.Color) s.Attr {
	return s.Shadow(s.BoxShadow{Y: 1, Blur: blur, Color: drop}, s.BoxShadow{Y: 1, Color: lit, Inset: true})
}
