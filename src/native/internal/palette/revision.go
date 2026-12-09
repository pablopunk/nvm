package palette

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// touch tells the view the model changed: the bindings reading rev run again, and the next frame runs the palette's
// bookkeeping of what it shows (afterFrame). A side's palette touches the palette it is drawn in.
func (p *Palette) touch() {
	if p.parent != nil {
		p.parent.touch()
		return
	}
	if p.rev == nil {
		return
	}
	p.rev.Set(p.rev.Peek() + 1)
	if p.frameLoop != nil {
		p.frameLoop.Start()
	}
}

// revision reads the model's revision in a binding, so the binding follows every change of the model.
func (p *Palette) revision() uint64 {
	if p.rev == nil {
		return 0
	}
	return p.rev.Get()
}

// Revision reads the palette's revision for a Body, in a binding or a ui.Watch: what reads it follows every change of
// the palette, such as the Refresh or Redraw an owner calls after the state its page shows changed.
func (p *Palette) Revision() uint64 { return p.revision() }

// post runs fn on the UI thread through the window and touches the view after it. It is safe from any goroutine.
func (p *Palette) post(fn func()) {
	p.win.Update(func() {
		fn()
		p.touch()
	})
}

// Redraw reads the hooks of the views again (Loading, Pending, EmptyFn, HintFn, TitleFn, Side, Primary and the
// others), after state they read changed outside the palette. It is safe from any goroutine.
func (p *Palette) Redraw() {
	if p.win != nil {
		p.post(func() {})
	}
}

// startFrames makes the loop that runs the bookkeeping of a frame after each change. It runs in the palette's view.
func (p *Palette) startFrames() {
	p.frameLoop = ui.OnFrame(func(ui.Frame) bool {
		p.afterFrame()
		return false
	})
}

// afterFrame does what the frame showing a change decides: it records the row Enter runs, announces the choice and
// alerts, runs a pending default Enter, reveals a newly shown window, focuses the page's input and reports navigation.
func (p *Palette) afterFrame() {
	frame := p.captureNavigationFrame()
	p.settleFrame()
	if side := p.cur().sideNow(); side != nil && side.shell != nil {
		side.shell.settleFrame()
	}
	p.resolveDefaultEnter(p.cur(), p.trimmedQuery(), p.shownView == p.cur() && p.shownQuery == p.trimmedQuery() && p.settled)
	p.revealRenderedWindow()
	if p.opts.OnNavigation != nil {
		p.reportNavigationFrame(frame)
	}
}

// settleFrame is the bookkeeping of one palette, the window's or a side's: what the frame shows of its rows.
func (p *Palette) settleFrame() {
	if p.chosen < 0 && len(p.results) > 0 {
		p.chosen = 0
	}
	p.recordPresentedChoice()
	p.hostWroteQuery = false
	p.announceChoice()
	p.announceNotice()
	p.applyFocus()
}

// trimmedQuery is the query the rows answer: the field's text without its surrounding spaces.
func (p *Palette) trimmedQuery() string { return strings.TrimSpace(p.queryText()) }
