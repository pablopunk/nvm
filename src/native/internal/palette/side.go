package palette

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// Side is a page drawn beside the page that holds it, as 1.x's builder workspace draws its extension preview. It is a
// palette of its own over the window of the palette that holds it: its own pages, search or title, rows and action
// menu. While the side has the focus it takes the keys; Escape leaves its pages first, then gives the focus back.
type Side struct {
	root    *View
	shell   *Palette
	host    *Palette
	focused bool
}

// NewSide returns a side whose first page is root. It is drawn by the view that returns it from View.Side. SetRoot
// replaces the page, and Refresh searches the side's rows again after its data changed.
func NewSide(root *View) *Side {
	return &Side{root: root}
}

// Focused reports whether the side has the keyboard. A nil side has none.
func (s *Side) Focused() bool {
	return s != nil && s.focused
}

// Focus gives the keyboard to the side: its search field, or its list when its title hides the field.
func (s *Side) Focus() {
	if s == nil {
		return
	}
	s.focused = true
	if s.shell != nil {
		s.shell.focusInput()
	}
	s.touchHost()
}

// touchHost tells the palette the side is drawn in that the side changed.
func (s *Side) touchHost() {
	if s.host != nil {
		s.host.touch()
	}
}

// Blur gives the keyboard back to the page that holds the side, its input.
func (s *Side) Blur() {
	if !s.Focused() {
		return
	}
	s.unfocus()
	if s.host != nil {
		s.host.focusInput()
	}
	s.touchHost()
}

// unfocus clears the side's focus without moving the keyboard anywhere.
func (s *Side) unfocus() {
	if s != nil {
		s.focused = false
	}
}

// SetRoot replaces the side's first page and leaves every page above it.
func (s *Side) SetRoot(root *View) {
	s.root = root
	if s.shell != nil {
		s.shell.replaceRoot(root)
	}
	s.touchHost()
}

// Refresh searches the side's rows again, keeping the cursor where it is. It is safe from any goroutine.
func (s *Side) Refresh() {
	if s != nil && s.shell != nil {
		s.shell.Refresh()
	}
}

// onKey routes a key to the side while it has the focus. Escape is the side's own: it pops a page, or gives the focus
// back at its first page, and never hides the palette.
func (s *Side) onKey(k ui.KeyEvent) bool {
	if !s.shell.actionsOpen && is(k, 0, ui.KeyEscape) {
		if len(s.shell.stack) > 1 {
			s.shell.Pop()
		} else {
			s.Blur()
		}
		return true
	}
	return s.shell.routeKey(s.shell.cur(), k)
}

// replaceRoot leaves every page and makes v the first page, searched again. It is how a side swaps its page.
func (p *Palette) replaceRoot(v *View) {
	for len(p.stack) > 1 {
		p.leave(p.cur())
		p.stack = p.stack[:len(p.stack)-1]
	}
	if p.stack[0] != v {
		p.leave(p.stack[0])
	}
	p.stack[0] = v
	p.clearQuery()
	p.resetActionMenu()
	p.shownView = nil
	p.search()
}

// bind creates the side's palette the first time the host draws it, over the host's options and window.
func (s *Side) bind(host *Palette) {
	if s.shell != nil {
		return
	}
	s.host = host
	s.shell = New(host.sideOptions(s.root))
	s.shell.parent, s.shell.rev, s.shell.side = host, host.rev, s
	s.shell.Attach(sideWindow{host: host})
	s.shell.search()
	if s.focused {
		s.shell.focusInput()
	}
}

// draw draws the side's chrome and its page: the title or search row, the notices and the rows or body. It paints no
// surface of its own, so the side shares the glass of the page beside it. Its page is made again when another page of
// the side comes on top.
func (s *Side) draw(host *Palette) {
	if s.root == nil {
		return
	}
	s.bind(host)
	ui.Row().Style(style.Grow(1), style.Height(style.Fill), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		s.focusEdge()
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			ui.DynamicOn(s.shell.pageKey, func(key pageKey) { s.page(key.view) })
		})
	})
}

// page is one page of the side: its header over its rows or body.
func (s *Side) page(v *View) {
	shell := s.shell
	shell.wantFocus = shell.wantFocus || shell.ownsKeyboard()
	shell.header(v)
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		if v.Body != nil {
			v.Body(shell)
			return
		}
		shell.listBody(v)
	})
}

// focusEdge marks the side that has the focus with a thin accent edge on its left, as 1.x's focused preview pane does.
func (s *Side) focusEdge() {
	accent := design.Tokens().AccentEmphasis
	edge := func() style.Color {
		s.host.revision()
		if s.focused {
			return accent
		}
		return style.Transparent
	}
	ui.Column().Style(style.Width(2), style.Height(style.Fill), style.Background(edge)).Children(func() {})
}

// sideWindow is the window of a side: the window of the palette that holds it. Its updates redraw that window, and its
// hide hides the palette, since a side has no window of its own.
type sideWindow struct {
	host *Palette
}

func (w sideWindow) Update(fn func())     { w.host.win.Update(fn) }
func (w sideWindow) Show()                {}
func (w sideWindow) Hide()                { w.host.Hide() }
func (w sideWindow) IsVisible() bool      { return w.host.win.IsVisible() }
func (w sideWindow) IsFocused() bool      { return w.host.win.IsFocused() }
func (w sideWindow) Focus()               {}
func (w sideWindow) Size() (int, int)     { return w.host.win.Size() }
func (w sideWindow) SetPosition(x, y int) {}

// sideOptions are the options of a side's palette: the host's clock, search mode, icons, drags and toasts, with none of
// the palette's own history, learning, placement, focus or show hooks.
func (p *Palette) sideOptions(root *View) Options {
	return Options{
		Root:        root,
		Clock:       p.opts.Clock,
		Synchronous: p.opts.Synchronous,
		Icon:        p.opts.Icon,
		DragRow:     p.opts.DragRow,
		Feedback:    p.opts.Feedback,
	}
}
