package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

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

// A tool that prepares its target makes every spelling of one target share the refusal, while another target asks.
func TestARefusalCoversEverySpellingOfThePreparedTarget(t *testing.T) {
	var runs atomic.Int32
	tool := confirmingEcho(&runs)
	tool.Prepare = func(_ context.Context, args json.RawMessage) (Prepared, error) {
		var in struct{ Text string }
		_ = json.Unmarshal(args, &in)
		return Prepared{Target: strings.ToLower(strings.TrimSpace(in.Text))}, nil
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
