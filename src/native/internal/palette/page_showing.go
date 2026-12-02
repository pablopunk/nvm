package palette

// PageShowing names one showing of the palette and the page it showed. A host binds an approval to it, so what the
// user allowed on a page never runs after they dismissed the palette or left that page.
type PageShowing struct {
	view  *View
	shows int
}

// CurrentPageShowing is the showing and page on screen now, and false while the palette is hidden.
func (p *Palette) CurrentPageShowing() (PageShowing, bool) {
	if !p.win.IsVisible() {
		return PageShowing{}, false
	}
	return PageShowing{view: p.cur(), shows: p.shows}, true
}

// StillPresents reports whether the palette still shows the page of at, in the same showing.
func (p *Palette) StillPresents(at PageShowing) bool {
	current, visible := p.CurrentPageShowing()
	return visible && at.view != nil && current == at
}
