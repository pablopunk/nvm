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
				for range max(g.Columns, 1) {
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
