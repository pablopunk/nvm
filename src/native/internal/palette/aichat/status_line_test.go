package aichat

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// TestStatusLineNamesTheStepAndWhatItWorksOn checks each step of a turn says what it does and on what, and that no
// turn shows nothing.
func TestStatusLineNamesTheStepAndWhatItWorksOn(t *testing.T) {
	cases := []struct {
		name     string
		messages []chat.Message
		want     liveStatus
	}{
		{"thinking", []chat.Message{user("hi"), {Author: chat.AuthorAssistant, Status: chat.StatusStreaming, Reasoning: "First idea.\n\n**Checking** sysctl\n"}},
			liveStatus{label: "Thinking", icon: "brain", detail: "Checking sysctl"}},
		{"tool", []chat.Message{user("hi"), {Author: chat.AuthorTool, Status: chat.StatusRunning, Tool: &chat.ToolRun{Name: "read_file", Label: "read_file", Input: "notes.md\n lines 1-40"}}},
			liveStatus{label: "Reading a file", icon: "file-text", detail: "notes.md lines 1-40"}},
		{"writing", []chat.Message{user("hi"), {Author: chat.AuthorAssistant, Status: chat.StatusStreaming, Text: "Sure"}},
			liveStatus{label: "Writing", icon: "sparkles"}},
	}
	for _, c := range cases {
		got, live := statusOf(c.messages, presentChat(c.messages), false)
		if !live || got != c.want {
			t.Errorf("%s: status = %+v, live %v; want %+v", c.name, got, live, c.want)
		}
	}
	done := []chat.Message{user("hi"), {Author: chat.AuthorAssistant, Status: chat.StatusComplete, Text: "Done", Reasoning: "why"}}
	if _, live := statusOf(done, presentChat(done), false); live {
		t.Error("a finished turn still shows a status")
	}
}

// TestReasoningNeverBecomesAConversationRow keeps a reply that only thought out of the transcript.
func TestReasoningNeverBecomesAConversationRow(t *testing.T) {
	messages := []chat.Message{user("hi"), {Author: chat.AuthorAssistant, Status: chat.StatusComplete, Reasoning: "thinking only", Calls: nil}}
	if got := presentChat(messages).visible; len(got) != 1 {
		t.Fatalf("visible = %v; want only the user's message", got)
	}
}
