package palette

import (
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

func fittedBodyHeight(v *View) int {
	if v.fitBodyHeight == 0 {
		return design.FooterClearance + 3*design.ControlHeight
	}
	return min(DefaultHeight, v.fitBodyHeight)
}

func (p *Palette) drawBody(c *ui.Context, v *View) {
	if !v.FitBody || p.opts.Layout != LayoutLauncher {
		v.Body(c, p)
		return
	}
	body := ui.Column(c).Key("fitted-body").Shrink(0)
	body.Children(func() { v.Body(c, p) })
	// The measurement is from the preceding layout. An unconstrained body can
	// grow even when the previous window size clipped it.
	bounds := body.LayoutBounds()
	if bounds.H == 0 {
		c.AnimationFrame()
		return
	}
	v.fitBodyHeight = int(math.Ceil(float64(bounds.Y+bounds.H))) + design.FooterClearance
	if p.cur() == v {
		p.resizePresentation(false)
	}
}
