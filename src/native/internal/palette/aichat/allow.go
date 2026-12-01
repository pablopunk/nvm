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

// canAllow reports whether the host offers its Allow for a question the transcript shows waiting.
func (x *ExtensionChat) canAllow() bool {
	return x.spec.Allow != nil && x.waitingQuestionToken() != ""
}

// allowQuestion presents token, captured when the control that allows was drawn, to the host's Allow, which checks it
// against the question the chat store has waiting and refuses it when they differ.
func (x *ExtensionChat) allowQuestion(h search.Host, token string) {
	x.page.list.ScrollToEnd()
	x.spec.Allow(h, token)
}

// allowHint is Allow as a key hint for the question token, keyed by it, so a press on the Allow of one question never
// clicks the Allow drawn for the next.
func allowHint(token string) design.KeyHint {
	return design.KeyHint{Title: allowTitle, Key: palette.KeyLabel(allowKeyLabel), Emphasized: true, Identity: "allow:" + token}
}

// allowButton is the activity row's Allow, bound to the question the row shows this frame. ⌘Enter answers the question
// this button was last drawn for.
func (x *ExtensionChat) allowButton(c *ui.Context) {
	if !x.canAllow() {
		return
	}
	token := x.waitingQuestionToken()
	x.drawnAllowToken = token
	design.HintButton(c, allowHint(token), func() { x.allowQuestion(x.host, token) })
}

// composerIsEmpty reports whether nothing is typed, composed by an input method or attached, the only state in which
// ⌘Enter allows. An input method's marked text is not in the draft until it is committed, so it is checked apart.
func (x *ExtensionChat) composerIsEmpty() bool {
	return !x.canSend(strings.TrimSpace(x.draft)) && !x.composing
}

// rearmAllowShortcutOnceModifierIsReleased lets ⌘Enter allow again only after ⌘ was let go since it last allowed: the
// auto-repeat of a held ⌘Enter keeps ⌘ down, so it can never allow the question that waits next.
func (x *ExtensionChat) rearmAllowShortcutOnceModifierIsReleased(c *ui.Context) {
	if x.allowShortcutSpent && c.Modifiers()&palette.Mod == 0 {
		x.allowShortcutSpent = false
	}
}

// allowShortcut answers ⌘Enter: it allows the question whose Allow the row drew last, only while the composer is empty,
// and does nothing while something is typed or attached, when the footer offers Send. It runs only while the action
// menu is closed.
func (x *ExtensionChat) allowShortcut(c *ui.Context, h search.Host) bool {
	x.rearmAllowShortcutOnceModifierIsReleased(c)
	if !c.Shortcut(palette.Mod, ui.KeyEnter) {
		return false
	}
	if token := x.drawnAllowToken; token != "" && !x.allowShortcutSpent && x.spec.Allow != nil && x.composerIsEmpty() {
		x.allowShortcutSpent = true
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
