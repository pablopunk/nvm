package aichat

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// allowKeyLabel is the dedicated shortcut of Allow. Enter alone never allows: it only sends what is typed.
const allowKeyLabel = "⌃↵"

// allowTitle names the host's Allow wherever it shows: the activity row and the footer. The action menu has no Allow.
const allowTitle = "Allow"

// waitingQuestionToken is the host-issued token of the question the transcript row shows waiting, or empty when none
// waits.
func (x *ExtensionChat) waitingQuestionToken() string {
	if !x.presentation.awaiting || x.presentation.activity < 0 {
		return ""
	}
	m := x.spec.Messages[x.presentation.activity]
	if m.Status != chat.StatusAwaiting || m.Tool == nil {
		return ""
	}
	return m.Tool.ApprovalToken
}

// canAllow reports whether the host offers its Allow for a question the transcript shows waiting. A request the row
// cut is allowed only after the user opened it whole, so no answer covers a part the user could not see.
func (x *ExtensionChat) canAllow() bool {
	return x.spec.Allow != nil && x.waitingQuestionToken() != "" && !x.requestNeedsReading()
}

// allowQuestion presents token, captured when the control that allows was drawn, to the host's Allow, which checks it
// against the question the chat store has waiting and refuses it when they differ.
func (x *ExtensionChat) allowQuestion(h search.Host, token string) {
	x.page.list.ScrollToEnd()
	x.spec.Allow(h, token)
}

// allowHint is Allow as a key hint for the question token, keyed by it, so a press on the Allow of one question never
// clicks the Allow drawn for the next. It shows the shortcut only where the view offers it.
func (x *ExtensionChat) allowHint(token string) design.KeyHint {
	hint := design.KeyHint{Title: allowTitle, Emphasized: true, Identity: "allow:" + token}
	if x.spec.KeyboardAllow {
		hint.Key = palette.KeyLabel(allowKeyLabel)
	}
	return hint
}

// allowButton is the activity row's Allow, bound to the question the row shows this frame. ⌘Enter answers the question
// this button was last drawn for.
func (x *ExtensionChat) allowButton() {
	if !x.canAllow() {
		return
	}
	token := x.waitingQuestionToken()
	x.drawnAllowToken = token
	design.HintButton(x.allowHint(token), func() { x.allowQuestion(x.host, token) })
	x.lastingAllowButtons(token)
}

// lastingAllowTitles name the lasting answers a question may offer besides Allow.
var lastingAllowTitles = map[string]string{"chat": "Allow for This Chat", "always": "Always Allow"}

// lastingAllowButtons draws one button per lasting answer the waiting row offers, keyed by the question token. They
// have no shortcut: only Allow, which allows once, does.
func (x *ExtensionChat) lastingAllowButtons(token string) {
	if x.spec.AllowLasting == nil {
		return
	}
	for _, scope := range x.waitingQuestionScopes() {
		title, known := lastingAllowTitles[scope]
		if !known {
			continue
		}
		hint := design.KeyHint{Title: title, Identity: "lasting-" + scope + ":" + token}
		design.HintButton(hint, func() {
			x.page.list.ScrollToEnd()
			x.spec.AllowLasting(x.host, token, scope)
		})
	}
}

// waitingQuestionScopes are the lasting answers the question the transcript shows waiting offers.
func (x *ExtensionChat) waitingQuestionScopes() []string {
	if x.waitingQuestionToken() == "" {
		return nil
	}
	return x.spec.Messages[x.presentation.activity].Tool.AllowScopes
}

// composerIsEmpty reports whether nothing is typed, composed by an input method or attached, the only state in which
// ⌘Enter allows. An input method's marked text is not in the draft until it is committed, so it is checked apart.
func (x *ExtensionChat) composerIsEmpty() bool {
	return !x.canSend(strings.TrimSpace(x.draft)) && !x.composing
}

// allowShortcut answers a ⌘Enter pressed anew: it allows the question whose Allow the row drew last, only while the
// view offers the shortcut and the composer is empty, and does nothing while something is typed or attached, when the
// footer offers Send. The auto-repeat of a held ⌘Enter is no press, so it never allows the question that waits next.
// It runs only while the action menu is closed.
func (x *ExtensionChat) allowShortcut(h search.Host) bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.ShortcutPress is not in 1.0's *ui.Context
	if !c.ShortcutPress(palette.Mod, ui.KeyEnter) {
		return false
	}
	if token := x.drawnAllowToken; token != "" && x.spec.Allow != nil && x.spec.KeyboardAllow && x.composerIsEmpty() {
		x.allowQuestion(h, token)
	}
	return true
}

// actionsVersion names the question the action panel's Show Full Request was built for, so the palette rebuilds an open
// panel when another question starts to wait.
func (x *ExtensionChat) actionsVersion() string {
	if x.specFrom != nil {
		x.SetSpec(x.specFrom())
	}
	return x.waitingQuestionToken()
}
