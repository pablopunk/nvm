package aichat

import (
	"testing"
	"time"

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
			liveStatus{label: "Thinking", detail: "Checking sysctl", since: goldenNow}},
		{"tool", []chat.Message{user("hi"), {Author: chat.AuthorTool, Status: chat.StatusRunning, Tool: &chat.ToolRun{Name: "read_file", Label: "read_file", Input: "notes.md\n lines 1-40"}}},
			liveStatus{label: "Reading a file", detail: "notes.md lines 1-40", since: goldenNow}},
		{"writing", []chat.Message{user("hi"), {Author: chat.AuthorAssistant, Status: chat.StatusStreaming, Text: "Sure"}},
			liveStatus{label: "Writing", since: goldenNow}},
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

// TestElapsedShowsOnlyOnceATurnRunsAWhile keeps the first seconds quiet, then counts seconds, then minutes.
func TestElapsedShowsOnlyOnceATurnRunsAWhile(t *testing.T) {
	for _, c := range []struct {
		after time.Duration
		want  string
	}{{2 * time.Second, ""}, {12 * time.Second, "12s"}, {64 * time.Second, "1m 04s"}} {
		if got := elapsedLabel(goldenNow, goldenNow.Add(c.after)); got != c.want {
			t.Errorf("after %v: %q; want %q", c.after, got, c.want)
		}
	}
	if got := elapsedLabel(time.Time{}, goldenNow); got != "" {
		t.Errorf("an unknown start shows %q", got)
	}
}
