package aichat

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// awaitingToolSpec is a transcript whose newest tool call, c1, waits for the user's answer, with a Send that records each
// message the composer hands the view and a host Allow that records each call it allows.
func awaitingToolSpec(sent, allowed *[]string) ExtensionChatSpec {
	return ExtensionChatSpec{
		Messages: []chat.Message{
			{Author: chat.AuthorUser, Text: "Read my clipboard"},
			{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: "read_clipboard", Label: "read_clipboard"}},
		},
		Send:  func(_ search.Host, text string, _ []chat.Image) { *sent = append(*sent, text) },
		Allow: func(_ search.Host, callID string) { *allowed = append(*allowed, callID) },
	}
}

// Enter on an empty composer allows the waiting call the transcript shows, by its ID, through the host's Allow, and never
// hands the view an empty message it could turn into an allow of another call.
func TestEmptyEnterAllowsTheShownCallThroughTheHost(t *testing.T) {
	var sent, allowed []string
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(awaitingToolSpec(&sent, &allowed))
	if !x.send("") {
		t.Fatal("Enter on an empty composer did nothing while a tool call waits")
	}
	if len(sent) != 0 || len(allowed) != 1 || allowed[0] != "c1" {
		t.Fatalf("sent %q and allowed %q; want only the shown call allowed", sent, allowed)
	}
}

// Without the host's Allow, as in an extension's own chat view, an empty Enter answers nothing.
func TestEmptyEnterAllowsNothingWithoutTheHostsAllow(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	spec.Allow = nil
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	if x.send("") || len(sent) != 0 {
		t.Fatalf("an empty composer sent %q", sent)
	}
	for _, action := range x.actions() {
		if action.Title == "Allow" {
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
	if x.send("") || len(sent)+len(allowed) != 0 {
		t.Fatalf("an empty composer sent %q and allowed %q with no tool call waiting", sent, allowed)
	}
}
