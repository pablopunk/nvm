package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Depth rules: flat fills, a lit top edge, a soft shadow below raised things, a groove for dividers. The
	// only gradient is the gold glossy key of a prominent control. Surfaces are told apart by light, not by
	// heavy outlines.
)

func mix(a, b s.Color, t float32) s.Color {
	m := func(x, y uint8) uint8 { return uint8(float32(x)*(1-t) + float32(y)*t) }
	// TODO(mygo 1.0): style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex
	return s.Color{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: a.A}
}

func lighten(c s.Color, t float32) s.Color { return mix(c, s.RGB(255, 255, 255), t) }
func darken(c s.Color, t float32) s.Color  { return mix(c, s.RGB(0, 0, 0), t) }

// Etched leaves breathing room between regions on the continuous glass surface.
func Etched() {
	ui.Box().Style(s.Height(4))
}

// Glossy fills a colored control with a vertical sheen, a lit top edge and a soft contact shadow.
func Glossy(e ui.Element, col s.Color, radius float32, shadow float32) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gradient is an attribute now: put ui.GradientFill(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	return e.Radius(radius).Gradient(lighten(col, 0.04), col, 180).
		Border(1, darken(col, 0.22).Alpha(0.35)).
		InsetShadow(0, 1, 0, 0, s.RGBA(255, 255, 255, 0.22)).
		Shadow(0, 1, 2+shadow, 0, s.RGBA(0, 0, 0, 0.14))
}

// selectionEdgeWidth is the width of a selection plate's edge.
const selectionEdgeWidth = 1

// PlatePadding is the padding of a selectable row. A selected row draws its edge as a border, which takes layout
// space, so it gives that space up from its padding: the content sits where it sits unselected.
func PlatePadding(e ui.Element, selected bool, vertical, horizontal float32) ui.Element {
	if selected {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		return e.Padding(vertical-selectionEdgeWidth, horizontal-selectionEdgeWidth)
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	return e.Padding(vertical, horizontal)
}

// SelectedFill is the highlighted row: a lit warm plate with a faint gold edge, stronger when prominent. Its row is
// padded by PlatePadding.
func SelectedFill(e ui.Element, k *TokenSet, prominent bool) ui.Element {
	if prominent {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		return e.Background(k.AccentMuted).
			Border(selectionEdgeWidth, k.AccentEmphasis).InsetShadow(0, 1, 0, 0, k.Hi).Shadow(0, 1, 3, 0, k.Lo)
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Background(k.Selected).Border(selectionEdgeWidth, k.EdgeSubtle).
		InsetShadow(0, 1, 0, 0, k.Hi).Shadow(0, 1, 3, 0, k.Lo)
}
