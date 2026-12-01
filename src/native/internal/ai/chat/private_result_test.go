package chat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// privateCanary is private data a tool read, such as a password on the clipboard.
const privateCanary = "canary-5f1c-private-clipboard"

// peekTool reads private data: its result holds the canary.
func peekTool() agent.Tool {
	return agent.Tool{
		Name: "peek", Label: "Peeking", Schema: json.RawMessage(`{"type":"object"}`), ReadsPrivateData: true,
		Run: func(context.Context, json.RawMessage) (agent.Result, error) {
			return agent.Result{Text: "the clipboard holds " + privateCanary, Outcome: "Read 1 item"}, nil
		},
	}
}

// A private result reaches the model in the turn that read it only. The transcript keeps a stub, so the next turn's
// request and a fork of the chat never carry it.
func TestAPrivateResultIsLiveOnly(t *testing.T) {
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_1", Name: "peek", Arguments: []string{`{}`}}),
		fixtures.TextReply("I read it."),
		fixtures.TextReply("Next answer."),
		fixtures.TextReply("Forked answer."),
	)
	f := newScriptedFixture(t, toolsOf(t, peekTool()), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if !strings.Contains(backend.Requests()[1], privateCanary) {
		t.Fatal("the model did not read the private result in the turn that read it")
	}
	row := toolRows(f.messages(chat.ID))[0]
	if row.Text != privateResultStub || row.Tool.Outcome != "Read 1 item" {
		t.Fatalf("the transcript keeps %q (%q); want the stub", row.Text, row.Tool.Outcome)
	}

	if err := f.svc.Send(chat.ID, "and now?"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if next := backend.Requests()[2]; strings.Contains(next, privateCanary) || !strings.Contains(next, privateResultStub) {
		t.Fatalf("the next turn's request replays the private result: %s", next)
	}

	source := f.chatOf(chat.ID)
	fork, err := f.svc.ForkReply(source, len(source.Messages)-1)
	if err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(fork.ID)
	for _, message := range f.messages(fork.ID) {
		if strings.Contains(message.Text, privateCanary) {
			t.Fatalf("the fork copied the private result: %+v", message)
		}
	}
	if forked := backend.Requests()[3]; strings.Contains(forked, privateCanary) {
		t.Fatalf("the fork's request carries the private result: %s", forked)
	}
}

// A failure of a private call keeps neither its text nor its line, which may quote the data.
func TestAPrivateFailureKeepsNoDetails(t *testing.T) {
	text, outcome := keptResultOf(agent.Event{Status: agent.CallFailed, Private: true, Result: "tool failed: " + privateCanary, Outcome: "Failed: " + privateCanary})
	if text != privateResultStub || outcome != privateFailureOutcome {
		t.Fatalf("kept %q, %q", text, outcome)
	}
}
