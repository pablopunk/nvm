package palette

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// WindowLayout is how a palette sits in its window. The launcher is the panel; an extension window draws the view's
// title and subtitle over its page; a window whose title bar is hidden is a companion, which also starts with a strip
// that drags it, under the traffic lights.
type WindowLayout uint8

const (
	LayoutLauncher WindowLayout = iota
	LayoutWindow
	LayoutCompanion
)

// companionDragStrip is the height of the strip above the header of a companion window. It is the part of the window
// that drags it, as the 1.x companion window has.
const companionDragStrip = 36

// drawsWindowHeader reports whether the page's title and subtitle head the page. Only extension windows do.
func (p *Palette) drawsWindowHeader() bool {
	return p.opts.Layout == LayoutWindow || p.opts.Layout == LayoutCompanion
}

// dragsWindowFromStrip reports whether a strip above the header drags the window: companions have no native title bar.
func (p *Palette) dragsWindowFromStrip() bool {
	return p.opts.Layout == LayoutCompanion
}

// windowHeader is the header of an extension window: the view's title over its subtitle, as 1.x's window header is.
// The row drags the window when the title bar is hidden.
func (p *Palette) windowHeader(v *View) {
	k := design.Tokens()
	if p.dragsWindowFromStrip() {
		ui.Row().Style(s.Height(companionDragStrip), s.Width(s.Fill)).DragWindow()
	}
	ui.Row().Style(s.Padding(0, 14, 6, 14), s.Gap(10), s.Align(s.Baseline)).DragWindow().Children(func() {
		ui.Text(func() string { p.revision(); return viewTitle(v) }).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(k.Primary), s.SingleLine(true), s.Grow(1))
		if v.Subtitle != "" {
			ui.Text(v.Subtitle).Style(s.FontSize(12), s.TextColor(k.Muted), s.SingleLine(true))
		}
	})
}
