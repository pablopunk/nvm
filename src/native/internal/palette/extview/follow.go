package extview

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// revisionHost is a palette host whose revision a page can follow.
type revisionHost interface{ Revision() uint64 }

// redrawingHost is a palette host that reads its pages' hooks again on request, such as a title that follows the text.
type redrawingHost interface{ Redraw() }

// followHost reads the host's revision, so the binding reading it runs again after every change of the palette, such
// as the Refresh a session asks for once an extension's answer or a picture arrives.
func followHost(h search.Host) {
	if changes, ok := h.(revisionHost); ok {
		changes.Revision()
	}
}

// redrawHost asks the palette to read the page's hooks again, after a change the palette did not make, such as typing
// in a field the page draws itself.
func redrawHost(h search.Host) {
	if palette, ok := h.(redrawingHost); ok {
		palette.Redraw()
	}
}

// drawnOn makes a part of a page with draw, and makes it anew only when the look it shows changes. The look is read
// again after every change of the palette.
func drawnOn[K comparable](h search.Host, look func() K, draw func(K)) {
	ui.DynamicOn(func() K {
		followHost(h)
		return look()
	}, draw)
}

// showsOn draws the parts of a session's page that follow it on h: the palette the session's changes redraw, when the
// session was not opened on one.
func (s *Session) showsOn(h search.Host, draw func()) {
	if s.host == nil {
		s.bodyHost = h
	}
	draw()
}

// pressed reports whether k is key pressed with exactly mods, as a shortcut names it.
func pressed(k ui.KeyEvent, mods ui.Modifiers, key ui.Key) bool {
	return k.Mods == mods && k.Key == key
}
