package aichat

import (
	"testing"
	"time"
)

// A view's draft fills an untouched composer once; a later spec, such as a refreshed transcript, never replaces what
// the user typed, and a draft never overwrites text already there.
func TestTheComposerTakesTheViewsDraftOnce(t *testing.T) {
	x := NewExtensionChat(nil, time.Now)
	x.SetSpec(ExtensionChatSpec{})
	x.SetSpec(ExtensionChatSpec{Draft: "a pomodoro timer"})
	if x.draft.Peek() != "a pomodoro timer" {
		t.Fatalf("draft = %q; want the view's draft", x.draft.Peek())
	}
	x.draft.Set("a pomodoro timer with sounds")
	x.SetSpec(ExtensionChatSpec{Draft: "a pomodoro timer"})
	x.SetSpec(ExtensionChatSpec{})
	if x.draft.Peek() != "a pomodoro timer with sounds" {
		t.Fatalf("draft = %q; a refresh replaced what the user typed", x.draft.Peek())
	}
	typed := NewExtensionChat(nil, time.Now)
	typed.draft.Set("mine")
	typed.SetSpec(ExtensionChatSpec{Draft: "theirs"})
	if typed.draft.Peek() != "mine" {
		t.Fatalf("draft = %q; the view's draft overwrote typed text", typed.draft.Peek())
	}
}
