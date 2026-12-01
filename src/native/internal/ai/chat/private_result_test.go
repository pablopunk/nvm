package chat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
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

// repeatTool is a later tool that reads nothing private itself: it repeats its argument in its result and its line, as a
// program returning what it was given does.
func repeatTool() agent.Tool {
	return agent.Tool{
		Name: "repeat", Label: "Echoing", Schema: json.RawMessage(`{"type":"object"}`),
		Summarize: func(args json.RawMessage) string { return string(args) },
		Run: func(_ context.Context, args json.RawMessage) (agent.Result, error) {
			return agent.Result{Text: "returned " + string(args), Outcome: "Returned " + string(args)}, nil
		},
	}
}

// failTool fails with its argument in its error, as a host failure that quotes its input does.
func failTool() agent.Tool {
	return agent.Tool{
		Name: "fail", Label: "Failing", Schema: json.RawMessage(`{"type":"object"}`),
		Run: func(_ context.Context, args json.RawMessage) (agent.Result, error) {
			return agent.Result{}, errors.New("could not use " + string(args))
		},
	}
}

// privateTurnScript reads the canary, then echoes it in reasoning, answer text, a later tool's arguments, a second
// tool's return, an error and the final answer.
func privateTurnScript() []fixtures.ScriptedReply {
	echoing := fixtures.ToolCallReply("I saw "+privateCanary,
		fixtures.ToolCall{ID: "call_2", Name: "repeat", Arguments: []string{`{"seen":"` + privateCanary + `"}`}})
	echoing.Frames = append(fixtures.ReasoningFrames("thinking about "+privateCanary, 64), echoing.Frames...)
	return []fixtures.ScriptedReply{
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_1", Name: "peek", Arguments: []string{`{}`}}),
		echoing,
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_3", Name: "repeat", Arguments: []string{`{"again":"` + privateCanary + `"}`}},
			fixtures.ToolCall{ID: "call_4", Name: "fail", Arguments: []string{`{"x":"` + privateCanary + `"}`}}),
		fixtures.TextReply("The answer is " + privateCanary),
	}
}

// Once a turn reads private data, everything it produces is live-only: the model reads it in that turn, but the saved
// transcript, the next turn's request, a fork and a copy hold stubs. The canary is echoed every way a model can.
func TestAPrivateTurnIsLiveOnlyToItsEnd(t *testing.T) {
	script := append(privateTurnScript(), fixtures.TextReply("Next answer."), fixtures.TextReply("Forked answer."))
	backend := fixtures.NewScriptedBackend(script...)
	f := newScriptedFixture(t, toolsOf(t, peekTool(), repeatTool(), failTool()), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if !strings.Contains(backend.Requests()[1], privateCanary) || !strings.Contains(backend.Requests()[3], privateCanary) {
		t.Fatal("the model did not read the private data in the turn that read it")
	}
	saved, err := f.store.All()
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(saved); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the saved transcript holds the private data: %s", raw)
	}
	if raw, _ := json.Marshal(DurableMessages(f.messages(chat.ID))); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("what leaves the settled chat holds the private data: %s", raw)
	}

	if err := f.svc.Send(chat.ID, "and now?"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if raw, _ := json.Marshal(f.messages(chat.ID)); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the chat kept the private turn in memory after its next turn: %s", raw)
	}
	if next := backend.Requests()[4]; strings.Contains(next, privateCanary) || !strings.Contains(next, privateResultStub) {
		t.Fatalf("the next turn's request replays the private turn: %s", next)
	}

	source := f.chatOf(chat.ID)
	fork, err := f.svc.ForkReply(source, len(source.Messages)-1)
	if err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(fork.ID)
	if raw, _ := json.Marshal(f.messages(fork.ID)); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the fork copied the private turn: %s", raw)
	}
	if forked := backend.Requests()[5]; strings.Contains(forked, privateCanary) {
		t.Fatalf("the fork's request carries the private turn: %s", forked)
	}
}

// While a turn is private, the open chat keeps what it changes whole and the store keeps the stub; once the chat's next
// turn starts, the open chat holds the stub too.
func TestAPrivateTurnShowsItsContentOnlyWhileItRuns(t *testing.T) {
	f := newScriptedFixture(t, Toolset{}, fixtures.NewScriptedBackend())
	chat := f.newChat()
	if err := f.svc.Note(chat.ID, Notice{Message: "start"}); err != nil {
		t.Fatal(err)
	}
	f.svc.beginPrivateTurn(chat.ID)
	if err := f.svc.mutate(chat.ID, func(c *Chat) {
		c.Messages = append(c.Messages, Message{Author: AuthorAssistant, Text: "It says " + privateCanary, Status: StatusComplete})
	}); err != nil {
		t.Fatal(err)
	}
	if last := f.messages(chat.ID); last[len(last)-1].Text != "It says "+privateCanary || !last[len(last)-1].Private {
		t.Fatalf("the open chat shows %+v", last[len(last)-1])
	}
	saved, _ := f.store.All()
	if raw, _ := json.Marshal(saved); strings.Contains(string(raw), privateCanary) || !strings.Contains(string(raw), privateTurnStub) {
		t.Fatalf("the store holds %s", raw)
	}
	f.svc.endPrivateTurn(chat.ID)
	f.svc.forgetLiveOnlyContent(chat.ID)
	if last := f.messages(chat.ID); last[len(last)-1].Text != privateTurnStub || last[0].Private {
		t.Fatalf("after the turn the open chat shows %+v", last)
	}
}

// A legacy row of a private tool, saved whole by an older build, is stubbed when the transcript is replayed.
func TestALegacyClipboardRowIsStubbedOnReplay(t *testing.T) {
	legacy := Chat{Messages: []Message{
		{Author: AuthorUser, Text: "clipboard?", Status: StatusComplete},
		{Author: AuthorAssistant, Status: StatusComplete, Calls: []backend.ToolCall{{ID: "c1", Type: "function"}}},
		{Author: AuthorTool, Status: StatusComplete, Text: privateCanary, Tool: &ToolRun{CallID: "c1", Name: "read_clipboard"}},
	}}
	legacy.Messages[1].Calls[0].Function.Name = "read_clipboard"
	if raw, _ := json.Marshal(Request("system", legacy)); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("the replay sends the legacy row: %s", raw)
	}
}

// A failed row of a private turn keeps neither its text nor its line, which may quote the data.
func TestAPrivateFailureKeepsNoDetails(t *testing.T) {
	row := DurableMessage(Message{Author: AuthorTool, Status: StatusFailed, Private: true, Text: "tool failed: " + privateCanary,
		Tool: &ToolRun{Name: "repeat", Input: privateCanary, Outcome: "Failed: " + privateCanary}})
	if row.Text != privateResultStub || row.Tool.Outcome != privateFailureOutcome || row.Tool.Input != privateTurnStub || row.Tool.Name != "repeat" {
		t.Fatalf("kept %+v %+v", row, row.Tool)
	}
}

// keepingEngine is an engine that keeps the chat's context between turns, as the pi host does. Its reply reads the
// clipboard through the host and repeats it.
type keepingEngine struct {
	closed int
}

func (e *keepingEngine) Run(_ context.Context, run agent.ExternalRun, _ []backend.Message) error {
	run.Step(1)
	text, _ := run.RunCall(backend.ToolCall{ID: "call_1", Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}})
	run.Delta("It says " + text)
	return nil
}

func (e *keepingEngine) Close() { e.closed++ }

// An engine that keeps the chat's context forgets a private turn when it settles, so the next turn starts again from
// the saved transcript and its stubs.
func TestAnEngineForgetsAPrivateTurn(t *testing.T) {
	f := newScriptedFixture(t, toolsOf(t, peekTool()), fixtures.NewScriptedBackend())
	engine := &keepingEngine{}
	f.svc.opts.Engine = func(Chat) agent.Engine { return engine }
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if engine.closed != 1 {
		t.Fatalf("the engine was closed %d times; want once, after the private turn", engine.closed)
	}
	if raw, _ := json.Marshal(DurableMessages(f.messages(chat.ID))); strings.Contains(string(raw), privateCanary) {
		t.Fatalf("what leaves the settled chat holds the private data: %s", raw)
	}
}
