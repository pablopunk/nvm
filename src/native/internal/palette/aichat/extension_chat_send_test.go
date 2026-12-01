package aichat

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// awaitingToolSpec is a transcript whose newest tool call waits for the user's answer, and a Send that records each
// message the composer hands it.
func awaitingToolSpec(sent *[]string) ExtensionChatSpec {
	return ExtensionChatSpec{
		Messages: []chat.Message{
			{Author: chat.AuthorUser, Text: "Read my clipboard"},
			{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{Name: "read_clipboard", Label: "read_clipboard"}},
		},
		Send: func(_ search.Host, text string, _ []chat.Image, _ bool) { *sent = append(*sent, text) },
	}
}

// TestEmptyEnterSendsAnEmptyMessageWhileAToolCallWaits checks that Enter on an empty composer reaches the view's Send,
// which allows the waiting tool call, instead of being dropped by the composer.
func TestEmptyEnterSendsAnEmptyMessageWhileAToolCallWaits(t *testing.T) {
	var sent []string
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(awaitingToolSpec(&sent))
	if !x.send("") {
		t.Fatal("Enter on an empty composer did not send while a tool call waits")
	}
	if len(sent) != 1 || sent[0] != "" {
		t.Fatalf("sent = %q, want one empty message for the view to allow the call", sent)
	}
}

// TestEmptyEnterSendsNothingWithoutAWaitingToolCall keeps an empty composer inert when no tool call waits.
func TestEmptyEnterSendsNothingWithoutAWaitingToolCall(t *testing.T) {
	var sent []string
	spec := awaitingToolSpec(&sent)
	spec.Messages = spec.Messages[:1]
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	if x.send("") || len(sent) != 0 {
		t.Fatalf("an empty composer sent %q with no tool call waiting", sent)
	}
}

// typedSends is a composer whose Send records whether each message was typed.
func typedSends(typed *[]bool) *ExtensionChat {
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Send: func(_ search.Host, _ string, _ []chat.Image, isTyped bool) { *typed = append(*typed, isTyped) }})
	return x
}

// Only a message the user typed whole counts as typed: a paste into the draft, or a picture, makes it not typed, and the
// next draft starts typed again.
func TestOnlyAWhollyTypedMessageIsSentAsTyped(t *testing.T) {
	var typed []bool
	x := typedSends(&typed)
	x.send("open github.com")
	x.notePaste("github.com")
	x.send("open github.com")
	x.images = []chat.Image{{Name: "shot.png", MimeType: "image/png", Data: "AA=="}}
	x.send("open github.com")
	x.send("open github.com")
	want := []bool{true, false, false, true}
	if len(typed) != len(want) {
		t.Fatalf("typed = %v, want %v", typed, want)
	}
	for i := range want {
		if typed[i] != want[i] {
			t.Fatalf("typed = %v, want %v", typed, want)
		}
	}
}
