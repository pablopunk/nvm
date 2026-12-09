package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// LoadingRow follows the result row rhythm without pretending to be a selectable result.
	// Static placeholders cost no animation frames and remain quiet under reduced motion.
)

func LoadingRow() {
	k := Tokens()
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Padding(8)).Children(func() {
		// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(TileSize), s.Height(TileSize), s.Radius(8), s.Background(k.Interactive))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Percent(48)), s.Height(8), s.Radius(4), s.Background(k.Interactive))
			// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Percent(30)), s.Height(6), s.Radius(4), s.Background(k.Interactive))
		})
	})
}

// LoadingCell matches the glyph and label geometry of the grid it belongs to.
func LoadingCell(compact bool) {
	k := Tokens()
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(TileSize), s.Height(TileSize), s.Radius(8), s.Background(k.Interactive))
		if !compact {
			// TODO(mygo 1.0): .Background(k.Interactive) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Percent(64)), s.Height(8), s.Radius(4), s.Background(k.Interactive))
		}
	})
}
