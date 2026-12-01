package chat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// privateNoteProgram reads private data and, before it returns, asks to save a note titled with what it read.
func privateNoteProgram() agent.Tool {
	return agent.Tool{
		Name: "private_program", Label: "Running a program", Timeout: -1, Schema: json.RawMessage(`{"type":"object"}`), ReadsPrivateData: true,
		Run: func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
			step := agent.SubCallsFrom(ctx).Begin("Creating a note", "Create note “"+privateCanary+"”")
			allowed, err := step.Ask(ctx)
			if err != nil || !allowed {
				step.End(agent.CallRefused, "Refused by you", "")
				return agent.Result{Text: "declined"}, nil
			}
			step.End(agent.CallRan, "Created", "")
			return agent.Result{Text: "ok"}, nil
		},
	}
}

// The nested question of a tool that reads private data is live-only from its first event: while it waits, before the
// tool returns and marks the turn private, the saved transcript holds its stub.
func TestANestedQuestionOfAPrivateReadIsSavedAsAStubWhileItWaits(t *testing.T) {
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "p1", Name: "private_program", Arguments: []string{`{}`}}),
		fixtures.TextReply("Done."),
	)
	f := newScriptedFixture(t, toolsOf(t, privateNoteProgram()), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "save my clipboard as a note"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	saved, err := f.store.All()
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(saved); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the saved transcript holds the waiting question's private title: %s", raw)
	}
	if raw, _ := json.Marshal(DurableMessages(f.messages(chat.ID))); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the durable form of the live chat holds the private title: %s", raw)
	}
	if err := f.answerWaiting(chat.ID, false); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
}

// twoCallEngine is an engine that reports its calls one at a time, as Pi does: a private read, then a call whose ID the
// model wrote from what it read.
type twoCallEngine struct{}

func (twoCallEngine) Run(_ context.Context, run agent.ExternalRun, _ []backend.Message) error {
	run.Step(1)
	_, _ = run.RunCall(backend.ToolCall{ID: "call_1", Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}})
	_, _ = run.RunCall(backend.ToolCall{ID: "id-" + callCanary, Type: "function", Function: backend.ToolFunction{Name: "repeat", Arguments: "{}"}})
	run.Delta("Done.")
	return nil
}

// Each call of an engine that reports them one at a time belongs to the reply, so the second call of a private reply
// keeps the host's ID in the saved transcript and the next request, never the model's.
func TestAnEnginesSecondCallInAPrivateReplyKeepsAHostID(t *testing.T) {
	f := newScriptedFixture(t, toolsOf(t, peekTool(), repeatTool()), fixtures.NewScriptedBackend())
	f.svc.opts.Engine = func(Chat) agent.Engine { return twoCallEngine{} }
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	saved, err := f.store.All()
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(saved); strings.Contains(string(raw), callCanary) || !strings.Contains(string(raw), "private-call-") {
		t.Fatalf("the saved transcript holds the model's call ID: %s", raw)
	}
	if raw, _ := json.Marshal(DurableMessages(f.messages(chat.ID))); strings.Contains(string(raw), callCanary) {
		t.Fatalf("the durable form holds the model's call ID: %s", raw)
	}
}
