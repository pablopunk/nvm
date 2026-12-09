package design

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Lens gives a control the lens glass: the material every pill, field and bubble on the pane shares.
func Lens(e ui.Element, k *TokenSet) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Background(k.Lens).Border(1, k.LensEdge).InsetShadow(0, 1, 0, 0, k.LensHi).Shadow(0, 1, 3, 0, k.LensLo)
}

// GoldGlass gives the one action Enter runs the lens tinted gold.
func GoldGlass(e ui.Element, k *TokenSet) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Background(k.GoldGlass).Border(1, k.GoldGlassEdge).InsetShadow(0, 1, 0, 0, k.LensHi).Shadow(0, 1, 2, 0, k.LensLo)
}

// InnerPill gives a control nested in a group pill, such as a select, its plate of ink at alpha.
func InnerPill(e ui.Element, k *TokenSet) ui.Element {
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	return e.Background(k.Fill).Border(1, k.LensEdge).InsetShadow(0, 1, 0, 0, k.LensHi)
}

// FloatingLens is the lens for a control that floats over content, such as a footer group: the platform's glass blurs
// what scrolls under it, tinted as the lens, so rows never read through it.
func FloatingLens(e ui.Element, k *TokenSet) ui.Element {
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	return e.Material(glass.Glass{Tint: k.Lens}).Border(1, k.LensEdge).InsetShadow(0, 1, 0, 0, k.LensHi).
		Shadow(0, 1, 3, 0, k.LensLo)
}
