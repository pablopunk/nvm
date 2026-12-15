package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Light comes from above. A raised control catches it on top and shades the surface below.
// A recess catches light at the lower lip and shades its own interior.

// mix blends a toward b by t in sRGB. A color of the theme (a pair Tokens holds) mixes on each side, so the result
// follows the theme too.
func mix(a, b s.Color, t float32) s.Color {
	if light, dark, ok := a.Pair(); ok {
		return s.LightDark(mix(light, b, t), mix(dark, b, t))
	}
	m := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t) }
	return s.RGBA(m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), float32(a.A)/255)
}

func lighten(c s.Color, t float32) s.Color { return mix(c, s.RGB(255, 255, 255), t) }
func darken(c s.Color, t float32) s.Color  { return mix(c, s.RGB(0, 0, 0), t) }

// Etched leaves breathing room between regions on the continuous glass surface.
func Etched() {
	ui.Box().Style(s.Height(4))
}

// Glossy fills a colored control with a vertical sheen, a lit top edge and a soft contact shadow.
func Glossy(e ui.Element, col s.Color, radius float32, shadow float32) ui.Element {
	return e.Style(
		s.Radius(radius),
		ui.GradientFill(ui.LinearGradient{From: lighten(col, 0.04), To: col, Angle: 180}),
		s.BorderWidth(1), s.BorderColor(darken(col, 0.22).Alpha(0.35)),
		s.Shadow(
			s.BoxShadow{Y: 1, Blur: 2 + shadow, Color: s.RGBA(0, 0, 0, 0.14)},
			s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.22), Inset: true},
		),
	)
}

// Well recesses content below the pane. The top casts a shadow inside and the lower lip catches light.
func Well(e ui.Element, k *TokenSet, fill s.Color) ui.Element {
	return e.Style(s.Background(fill), edge(k.EdgeSubtle), s.Shadow(
		s.BoxShadow{Y: 1, Blur: InnerInset, Color: k.Lo, Inset: true},
		s.BoxShadow{Y: 1, Color: k.Hi},
	))
}

// selectionEdgeWidth is the width of a selection plate's edge.
const selectionEdgeWidth = 1

// PlatePadding is the padding of a selectable row. A selected row draws its edge as a border, which takes layout
// space, so it gives that space up from its padding: the content sits where it sits unselected.
func PlatePadding(e ui.Element, selected bool, vertical, horizontal float32) ui.Element {
	return e.Style(platePadding(vertical, horizontal), s.When(selected, selectedPlatePadding(vertical, horizontal)))
}

func platePadding(vertical, horizontal float32) s.Attr { return s.Padding(vertical, horizontal) }

func selectedPlatePadding(vertical, horizontal float32) s.Attr {
	return s.Padding(vertical-selectionEdgeWidth, horizontal-selectionEdgeWidth)
}

// SelectedFill is the highlighted row: a lit warm plate with a faint gold edge, stronger when prominent. Its row is
// padded by PlatePadding.
func SelectedFill(e ui.Element, k *TokenSet, prominent bool) ui.Element {
	return e.Style(selectedFillStyle(k, prominent))
}

// selectedFillStyle is SelectedFill as attributes, for a row whose selection is switched on by s.When.
func selectedFillStyle(k *TokenSet, prominent bool) s.Attr {
	fill, edge := k.Selected, k.EdgeSubtle
	if prominent {
		fill, edge = k.AccentMuted, k.AccentEmphasis
	}
	return s.Of(
		s.Background(fill), s.BorderWidth(selectionEdgeWidth), s.BorderColor(edge),
		litDrop(k.Hi, 3, k.Lo),
	)
}
