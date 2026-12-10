package aichat

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// awaitingToolSpec is a transcript whose newest tool call, c1, waits for the user's answer to the question q1, with a
// Send that records each message the composer hands the view and a host Allow that records each token it is given.
func awaitingToolSpec(sent, allowed *[]string) ExtensionChatSpec {
	return ExtensionChatSpec{
		Messages: []chat.Message{
			{Author: chat.AuthorUser, Text: "Read my clipboard"},
			{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: "read_clipboard", Label: "read_clipboard", ApprovalToken: "q1"}},
		},
		Send:          func(_ search.Host, text string, _ chat.Attachments, _ func()) { *sent = append(*sent, text) },
		Allow:         func(_ search.Host, token string) { *allowed = append(*allowed, token) },
		KeyboardAllow: true,
	}
}

// Enter on an empty or blank composer does nothing while a question waits: it neither sends nor allows, and the footer
// offers Allow under its own shortcut, never Send.
func TestEmptyEnterNeverAllows(t *testing.T) {
	for _, typed := range []string{"", "   ", "\n\t "} {
		var sent, allowed []string
		x := NewExtensionChat(nil, func() time.Time { return goldenNow })
		x.SetSpec(awaitingToolSpec(&sent, &allowed))
		x.draft.Set(typed)
		if x.send(typed) || len(sent)+len(allowed) != 0 {
			t.Fatalf("Enter on %q sent %q and allowed %q; want nothing", typed, sent, allowed)
		}
		if hint := x.primaryKey(); hint == nil || hint.Title != allowTitle || hint.Key == "↵" {
			t.Fatalf("the footer offers %+v over %q; want Allow under its own shortcut", hint, typed)
		}
	}
}

// Without the host's Allow, as in an extension's own chat view, nothing offers to allow.
func TestNothingAllowsWithoutTheHostsAllow(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	spec.Allow = nil
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	if x.send("") || len(sent) != 0 || x.primaryKey() != nil {
		t.Fatalf("an empty composer sent %q", sent)
	}
	for _, action := range x.actions() {
		if action.Title == allowTitle {
			t.Fatal("the panel offered Allow without the host's")
		}
	}
}

// TestEmptyEnterSendsNothingWithoutAWaitingToolCall keeps an empty composer inert when no tool call waits.
func TestEmptyEnterSendsNothingWithoutAWaitingToolCall(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	spec.Messages = spec.Messages[:1]
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	if x.send("") || len(sent)+len(allowed) != 0 || x.primaryKey() != nil {
		t.Fatalf("an empty composer sent %q and allowed %q with no tool call waiting", sent, allowed)
	}
}
