package aichat

import (
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// waitingCallID is the ID of the tool call the transcript shows waiting for the user, or empty when none waits.
func (x *ExtensionChat) waitingCallID() string {
	if !x.presentation.awaiting || x.presentation.activity < 0 {
		return ""
	}
	m := x.spec.Messages[x.presentation.activity]
	if m.Status != chat.StatusAwaiting || m.Tool == nil {
		return ""
	}
	return m.Tool.CallID
}

// canAllow reports whether the host offers its Allow for a call the transcript shows waiting.
func (x *ExtensionChat) canAllow() bool {
	return x.spec.Allow != nil && x.waitingCallID() != ""
}

// allowWaitingCall allows the call the transcript shows waiting, by its ID, and reports whether there was one.
func (x *ExtensionChat) allowWaitingCall() bool {
	if !x.canAllow() {
		return false
	}
	x.page.list.ScrollToEnd()
	x.spec.Allow(x.host, x.waitingCallID())
	return true
}

// allowAction is the action panel's Allow for the call the transcript shows waiting when the panel opens; it answers
// that call only, by its ID.
func (x *ExtensionChat) allowAction() *search.Action {
	if !x.canAllow() {
		return nil
	}
	callID := x.waitingCallID()
	return &search.Action{Title: "Allow", Dismiss: search.DismissNever, Run: func(h search.Host) { x.spec.Allow(h, callID) }}
}
