package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Depth rules: flat fills, a lit top edge, a soft shadow below raised things, a groove for dividers. The
// only gradient is the gold glossy key of a prominent control. Surfaces are told apart by light, not by
// heavy outlines.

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

// selectedFillStyle keeps selection independent of the row's layout.
func selectedFillStyle(k *TokenSet, prominent bool) s.Attr {
	if prominent {
		return s.Background(k.AccentMuted)
	}
	return s.Background(k.Selected)
}
