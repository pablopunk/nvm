package palette

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/design"
)

// coldLoading reserves a useful preview of the result layout. It owns no focus, selection,
// clocks or input handlers; cached results always use the ordinary interactive surface.
func (p *Palette) coldLoading(g *Grid) {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip), s.Padding(8)).Children(func() {
		if g == nil {
			for range 7 {
				design.LoadingRow()
			}
			return
		}
		rows := 3
		if g.Compact {
			rows = 6
		}
		for range rows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Padding(4, 8)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for range max(g.Columns, 1) {
					// TODO(mygo 1.0): .Height(g.CellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(g.CellHeight), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						design.LoadingCell(g.Compact)
					})
				}
			})
		}
	})
}

// pendingBatch reserves appended placeholders only for incremental results, never a whole-view refresh.
func (p *Palette) pendingBatch() bool {
	v := p.cur()
	return (p.shownView == v && p.pending) || (v.Pending != nil && v.Pending())
}
