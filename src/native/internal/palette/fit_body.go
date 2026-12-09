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

func (p *Palette) drawBody(v *View) {
	c := ui.Current()
	if !v.FitBody || p.opts.Layout != LayoutLauncher {
		v.Body(p)
		return
	}
	body := ui.Column().Key("fitted-body").Style(s.NoShrink(true))
	body.Children(func() { v.Body(p) })
	// The measurement is from the preceding layout. An unconstrained body can
	// grow even when the previous window size clipped it.
	bounds := body.LayoutBounds()
	if bounds.H == 0 {
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
		return
	}
	v.fitBodyHeight = int(math.Ceil(float64(bounds.Y+bounds.H))) + design.FooterClearance
	if p.cur() == v {
		p.resizePresentation(false)
	}
}
