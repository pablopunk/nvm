package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Placement is where a popover floats inside its pane: the distance from the right and the bottom edge, and
	// its width, in DIPs.
)

type Placement struct {
	Right, Bottom, Width float32
}

// ActionPlacement is where the action menu floats: over the footer at the right edge of the pane.
var ActionPlacement = Placement{Right: 12, Bottom: 44, Width: 290}

// Popover floats body over its pane at place: a raised, rounded surface with a lit top edge and a soft
// shadow, so it reads as lifted above the rows it covers.
func Popover(place Placement, body func()) {
	k := Tokens()
	// TODO(mygo 1.0): .Right(place.Right) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Bottom(place.Bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(place.Width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.Raised) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.EdgeStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .InsetShadow(k.Hi) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(k.Shadow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(k.Lo) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Position(s.Absolute), s.Right(place.Right), s.Bottom(place.Bottom), s.Width(place.Width), s.Radius(12), s.Background(k.Raised), s.BorderWidth(1), s.BorderColor(k.EdgeStrong), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: k.Hi, Inset: true}, s.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: 0, Color: k.Shadow}, s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: k.Lo}), s.Padding(5)).Children(body)
}
