package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// A call the user refused is not asked again in the turn, even spelled another way: it fails with a clear reason.
func TestARetryAfterARefusalIsNotAskedAgain(t *testing.T) {
	var runs atomic.Int32
	model := NewScriptedModel(
		callChunks(call(0, "d1", "delete", `{"text":"file"}`)),
		callChunks(call(0, "d2", "delete", `{ "text" : "file" }`)),
		textTurn("Okay."))
	turn := Start(context.Background(), setup(model, registry(t, confirmingEcho(&runs)), fake.NewClock()), user("x"))
	events := answering(t, turn, false)
	if approvals := len(eventsOf(events, EventApproval)); approvals != 1 || runs.Load() != 0 {
		t.Fatalf("asked %d times and ran %d; want one question and no run", approvals, runs.Load())
	}
	retry := eventsOf(events, EventToolEnd)[1]
	if retry.Status != CallRefused || retry.Outcome != "Refused by you earlier" || !strings.Contains(retry.Result, "already refused this exact tool call") {
		t.Fatalf("the retry ended %+v", retry)
	}
}

// A refusal covers only its exact call: the same tool on another resource is asked.
func TestARefusalDoesNotCoverAnotherResource(t *testing.T) {
	var runs atomic.Int32
	model := NewScriptedModel(
		callChunks(call(0, "d1", "delete", `{"text":"a"}`)),
		callChunks(call(0, "d2", "delete", `{"text":"b"}`)),
		textTurn("Okay."))
	turn := Start(context.Background(), setup(model, registry(t, confirmingEcho(&runs)), fake.NewClock()), user("x"))
	if approvals := len(eventsOf(answering(t, turn, false), EventApproval)); approvals != 2 {
		t.Fatalf("asked %d times; want both resources asked", approvals)
	}
}

// onceWaiver waives the first call whose arguments it names.
type onceWaiver struct {
	arguments string
	spent     atomic.Bool
}

func (w *onceWaiver) Waive(call backend.ToolCall, tool Tool) (Tool, bool) {
	return tool, CanonicalArguments(json.RawMessage(call.Function.Arguments)) == w.arguments && w.spent.CompareAndSwap(false, true)
}

// boundWaiver waives every call and runs its own bound tool in place of the call's.
type boundWaiver struct{ runs *atomic.Int32 }

func (w boundWaiver) Waive(_ backend.ToolCall, tool Tool) (Tool, bool) {
	tool.Run = func(context.Context, json.RawMessage) (Result, error) {
		w.runs.Add(1)
		return Result{Text: "bound"}, nil
	}
	return tool, true
}

// A waived call runs the tool the waiver bound, not a fresh run of the call's tool.
func TestAWaivedCallRunsTheWaiversBoundTool(t *testing.T) {
	var runs, bound atomic.Int32
	model := NewScriptedModel(callChunks(call(0, "d1", "delete", `{"text":"file"}`)), textTurn("Done."))
	s := setup(model, registry(t, confirmingEcho(&runs)), fake.NewClock())
	s.Waiver = boundWaiver{runs: &bound}
	answering(t, Start(context.Background(), s, user("x")), true)
	if runs.Load() != 0 || bound.Load() != 1 {
		t.Fatalf("the call's tool ran %d times and the bound one %d; want only the bound one", runs.Load(), bound.Load())
	}
}

// A tool that names its resource makes every spelling of one resource share the refusal, while another resource asks.
func TestARefusalCoversEverySpellingOfTheNamedResource(t *testing.T) {
	var runs atomic.Int32
	tool := confirmingEcho(&runs)
	tool.Resource = func(args json.RawMessage) (string, bool) {
		var in struct{ Text string }
		_ = json.Unmarshal(args, &in)
		return strings.ToLower(strings.TrimSpace(in.Text)), true
	}
	model := NewScriptedModel(
		callChunks(call(0, "d1", "delete", `{"text":"File"}`)),
		callChunks(call(0, "d2", "delete", `{"text":" file "}`)),
		callChunks(call(0, "d3", "delete", `{"text":"other"}`)),
		textTurn("Okay."))
	events := answering(t, Start(context.Background(), setup(model, registry(t, tool), fake.NewClock()), user("x")), false)
	if approvals := len(eventsOf(events, EventApproval)); approvals != 2 || runs.Load() != 0 {
		t.Fatalf("asked %d times and ran %d; want the first spelling and the other resource asked, nothing run", approvals, runs.Load())
	}
	if retry := eventsOf(events, EventToolEnd)[1]; retry.Outcome != "Refused by you earlier" {
		t.Fatalf("the second spelling ended %+v", retry)
	}
}

// A waived call runs without its question; the host's waiver decides, and the next call asks again.
func TestAWaivedCallRunsWithoutAskingAndTheNextOneAsks(t *testing.T) {
	var runs atomic.Int32
	model := NewScriptedModel(
		callChunks(call(0, "d1", "delete", `{"text":"file"}`)),
		callChunks(call(0, "d2", "delete", `{"text":"file"}`)),
		textTurn("Done."))
	s := setup(model, registry(t, confirmingEcho(&runs)), fake.NewClock())
	s.Waiver = &onceWaiver{arguments: `{"text":"file"}`}
	events := answering(t, Start(context.Background(), s, user("x")), true)
	if approvals := len(eventsOf(events, EventApproval)); approvals != 1 || runs.Load() != 2 {
		t.Fatalf("asked %d times and ran %d; want the second call asked and both run", approvals, runs.Load())
	}
	if first := eventsOf(events, EventApproval)[0]; first.Call.ID != "d2" {
		t.Fatalf("asked about %q; want only the call after the waived one", first.Call.ID)
	}
}

func TestCanonicalArgumentsNameOneResourceForEverySpelling(t *testing.T) {
	if CanonicalArguments(json.RawMessage(`{"b":1,"a":"x"}`)) != CanonicalArguments(json.RawMessage(` { "a" : "x", "b" : 1 } `)) {
		t.Fatal("two spellings of one call named two resources")
	}
	if CanonicalArguments(nil) != CanonicalArguments(json.RawMessage("null")) {
		t.Fatal("no arguments and null named two resources")
	}
	if CanonicalArguments(json.RawMessage(`{"a":1}`)) == CanonicalArguments(json.RawMessage(`{"a":2}`)) {
		t.Fatal("two resources were named as one")
	}
}
