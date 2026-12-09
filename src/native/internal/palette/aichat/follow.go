package aichat

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// revisionHost is a palette host whose revision a page can follow.
type revisionHost interface{ Revision() uint64 }

// followTheOwner reads the spec again, and hands the owner its host, as the page shows and after every change of the
// palette, such as the Refresh the owner calls once a streamed reply moved on.
func (x *ExtensionChat) followTheOwner(h search.Host) {
	changes, ok := h.(revisionHost)
	if !ok {
		x.pullSpec(h)
		return
	}
	ui.Watch(changes.Revision, func(uint64, uint64) { x.pullSpec(h) })
}

// pullSpec reads the spec from the owner, when it named where, and hands the owner the host.
func (x *ExtensionChat) pullSpec(h search.Host) {
	if x.specFrom != nil {
		x.SetSpec(x.specFrom())
	}
	if x.spec.Host != nil {
		x.spec.Host(h)
	}
}

// refocusWhenAReplyEnds gives the keyboard back to the composer when a reply finishes or stops to ask, so the user can
// answer at once, as 1.x does. Something else may have taken it while the reply ran: a tool that opened the browser, a
// click. The side page keeps it when the user gave it there, and an open action menu keeps it: closing the menu gives
// the keyboard back to the composer.
func (x *ExtensionChat) refocusWhenAReplyEnds() {
	ui.Watch(x.streamingNow, func(busy, was bool) {
		if was && !busy && !x.side.Focused() && !x.actionMenuOwnsKeyboard() {
			x.focusComposer()
		}
	})
}

// refocusWhenTheAnswersGoAway gives the keyboard to the composer as soon as the question whose Allow the user reached
// with Tab is answered or goes away, so it never stays on a button that is gone until the reply ends.
func (x *ExtensionChat) refocusWhenTheAnswersGoAway() {
	ui.Watch(x.canAllowNow, func(can, could bool) {
		if could && !can && x.answersHadKeyboard {
			x.answersHadKeyboard = false
			x.focusComposer()
		}
	})
}

// focusComposer gives the keyboard to the composer once it is made.
func (x *ExtensionChat) focusComposer() {
	if x.input.Valid() {
		x.input.Focus()
	}
}

// actionMenuOwnsKeyboard reports whether the palette's action menu is open over the chat.
func (x *ExtensionChat) actionMenuOwnsKeyboard() bool {
	menu, ok := x.host.(search.ActionMenuHost)
	return ok && menu.ActionMenuOpen()
}
