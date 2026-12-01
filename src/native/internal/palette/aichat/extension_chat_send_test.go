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
		Send:  func(_ search.Host, text string, _ []chat.Image) { *sent = append(*sent, text) },
		Allow: func(_ search.Host, token string) { *allowed = append(*allowed, token) },
	}
}

// Enter on an empty or blank composer does nothing while a question waits: it neither sends nor allows, and the footer
// offers Allow under its own shortcut, never Send.
func TestEmptyEnterNeverAllows(t *testing.T) {
	for _, typed := range []string{"", "   ", "\n\t "} {
		var sent, allowed []string
		x := NewExtensionChat(nil, func() time.Time { return goldenNow })
		x.SetSpec(awaitingToolSpec(&sent, &allowed))
		x.draft = typed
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

// An Allow built for one question presents that question's token, even after another question of the same call ID
// starts to wait, so the host refuses it; the panel's version moves with the question, so it builds Allow again.
func TestAnAllowBuiltForAnEarlierQuestionKeepsItsToken(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	earlier, version := findAction(t, x.actions(), allowTitle), x.actionsVersion()
	next := awaitingToolSpec(&sent, &allowed)
	next.Messages[1].Tool.ApprovalToken = "q2"
	x.SetSpec(next)
	earlier.Run(nil)
	findAction(t, x.actions(), allowTitle).Run(nil)
	if len(allowed) != 2 || allowed[0] != "q1" || allowed[1] != "q2" {
		t.Fatalf("allowed %q; want the earlier Allow to keep q1 and the rebuilt one to name q2", allowed)
	}
	if x.actionsVersion() == version {
		t.Fatal("the panel's version did not move with the waiting question")
	}
}
