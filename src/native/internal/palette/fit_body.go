package palette

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

func fittedBodyHeight(v *View) int {
	if v.fitBodyHeight == 0 {
		return design.FooterClearance + 3*design.ControlHeight
	}
	return min(DefaultHeight, v.fitBodyHeight)
}

// drawBody draws a Body page. A launcher body that fits its content is measured as it lays out, and the window takes
// its height with the footer below it.
func (p *Palette) drawBody(v *View) {
	if !v.FitBody || p.opts.Layout != LayoutLauncher {
		v.Body(p)
		return
	}
	body := ui.Column().Key("fitted-body").Style(s.NoShrink(true))
	body.Children(func() { v.Body(p) })
	size := body.Size()
	ui.Watch(func() ui.Size { return size.Get() }, func(measured, _ ui.Size) {
		if measured.Height == 0 {
			return
		}
		bounds := body.LayoutBounds()
		v.fitBodyHeight = int(math.Ceil(float64(bounds.Y+bounds.H))) + design.FooterClearance
		if p.cur() == v {
			p.resizePresentation(false)
		}
	})
}
