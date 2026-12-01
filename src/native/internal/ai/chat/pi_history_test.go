package chat

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// historyRecordingEngine is a fresh pi session: it keeps the history it is handed and answers in one line.
type historyRecordingEngine struct {
	history []backend.Message
}

func (e *historyRecordingEngine) Run(_ context.Context, run agent.ExternalRun, history []backend.Message) error {
	e.history = history
	run.Step(1)
	run.Delta("Second answer.")
	return nil
}

// toolHeavyReply is a question answered after more tool calls than the wire window holds.
func toolHeavyReply() []Message {
	messages := []Message{{Author: AuthorUser, Text: "What is in my downloads?", Status: StatusComplete}}
	for i := range MaxHistoryMessages {
		id := fmt.Sprintf("call_%d", i)
		messages = append(messages,
			Message{Author: AuthorAssistant, Status: StatusComplete, Calls: []backend.ToolCall{{ID: id, Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}}}},
			Message{Author: AuthorTool, Status: StatusComplete, Text: "file", Tool: &ToolRun{CallID: id, Name: "peek"}})
	}
	return append(messages, Message{Author: AuthorAssistant, Status: StatusComplete, Text: "Three invoices and a photo."})
}

// A fresh pi session after a long tool-heavy reply still reads the question and answer before it: the rows that pi
// leaves out never take the room of what was said.
func TestAFreshPiSessionKeepsTheConversationAfterAToolHeavyReply(t *testing.T) {
	f := newScriptedFixture(t, toolsOf(t, peekTool()), fixtures.NewScriptedBackend())
	engine := &historyRecordingEngine{}
	f.svc.opts.Engine = func(Chat) agent.Engine { return engine }
	chat := f.newChat()
	if err := f.svc.mutate(chat.ID, func(c *Chat) { c.Messages = toolHeavyReply() }); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Send(chat.ID, "Which one is newest?"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	var said []string
	for _, message := range engine.history {
		if message.Role == backend.RoleTool || len(message.ToolCalls) > 0 {
			t.Fatalf("pi was handed tool traffic: %+v", message)
		}
		said = append(said, string(message.Content))
	}
	joined := strings.Join(said, "\n")
	for _, want := range []string{"What is in my downloads?", "Three invoices and a photo.", "Which one is newest?"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("pi's history lost %q: %s", want, joined)
		}
	}
}
