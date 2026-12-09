package palette

// Lease is one lending of the keyboard: the presentation it was lent from, which ReclaimKeyboard takes back.
type Lease struct {
	shows, hides int
	ok           bool
}

// LendKeyboard hides the window so the app the palette was summoned over has the keyboard again, without ending the
// summon: no hide hook and no page's OnHide runs, and the stack, the query, the composer and the scroll stay as they
// are. It reports false, and changes nothing, when the palette is not presented. It runs on the UI thread.
func (p *Palette) LendKeyboard() (Lease, bool) {
	if !p.Presented() {
		return Lease{}, false
	}
	p.resetActionMenu()
	p.win.Hide()
	p.touch()
	return Lease{shows: p.shows, hides: p.hides, ok: true}, true
}

// ReclaimKeyboard presents the palette again as lease lent it, with the keyboard in the page's input. A palette that
// was shown or hidden by another route since, as the summon shortcut does, is left as that route left it. It runs on
// the UI thread.
func (p *Palette) ReclaimKeyboard(lease Lease) {
	if !lease.ok || lease.shows != p.shows || lease.hides != p.hides || p.win.IsVisible() {
		return
	}
	p.shows++
	p.blurred = false
	p.focusInput()
	p.win.Show()
	p.win.Focus()
}
