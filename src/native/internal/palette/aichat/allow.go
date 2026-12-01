package aichat

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// allowKeyLabel is the dedicated shortcut of Allow. Enter alone never allows: it only sends what is typed.
const allowKeyLabel = "⌃↵"

// allowTitle names the host's Allow wherever it shows: the activity row, the footer and the action panel.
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

// allowQuestion presents token, captured when the control that allows was built, to the host's Allow, which refuses it
// when that question no longer waits.
func (x *ExtensionChat) allowQuestion(h search.Host, token string) {
	x.page.list.ScrollToEnd()
	x.spec.Allow(h, token)
}

// allowAction is the action panel's Allow and its shortcut, bound to the question the transcript shows when the panel
// builds it. The panel builds it again when the waiting question changes.
func (x *ExtensionChat) allowAction() *search.Action {
	if !x.canAllow() {
		return nil
	}
	token := x.waitingQuestionToken()
	return &search.Action{Title: allowTitle, Label: palette.KeyLabel(allowKeyLabel), Key: ui.KeyEnter, Mods: palette.Mod,
		Dismiss: search.DismissNever, Run: func(h search.Host) { x.allowQuestion(h, token) }}
}

// allowHint is Allow as a key hint, for the activity row and the footer.
func allowHint() design.KeyHint {
	return design.KeyHint{Title: allowTitle, Key: palette.KeyLabel(allowKeyLabel), Emphasized: true}
}

// allowButton is the activity row's Allow, bound to the question the row shows this frame.
func (x *ExtensionChat) allowButton(c *ui.Context) {
	if !x.canAllow() {
		return
	}
	token := x.waitingQuestionToken()
	design.HintButton(c, allowHint(), func() { x.allowQuestion(x.host, token) })
}

// actionsVersion names the question the action panel's Allow and Show Full Request were built for, so the palette
// rebuilds an open panel when another question starts to wait.
func (x *ExtensionChat) actionsVersion() string {
	if x.specFrom != nil {
		x.SetSpec(x.specFrom())
	}
	return x.waitingQuestionToken()
}
