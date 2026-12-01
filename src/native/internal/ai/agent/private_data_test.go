package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// A private result makes the turn private to its end: the events before it are not private, and every event from it
// on is, the later calls, the reply text and the terminal event included.
func TestAPrivateResultMakesTheRestOfTheTurnPrivate(t *testing.T) {
	var sawPrivateTurn atomic.Bool
	program := Tool{Name: "program", Label: "Running", Schema: json.RawMessage(`{"type":"object"}`),
		Run: func(context.Context, json.RawMessage) (Result, error) {
			return Result{Text: "secret", Private: true}, nil
		}}
	later := Tool{Name: "later", Label: "Later", Schema: json.RawMessage(`{"type":"object"}`),
		Run: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			sawPrivateTurn.Store(PrivateDataFrom(ctx).WasRead())
			return Result{Text: "ok"}, nil
		}}
	model := NewScriptedModel(callChunks(call(0, "p1", "program", `{}`)), callChunks(call(0, "l1", "later", `{}`)), textTurn("Done."))
	events := drain(t, Start(context.Background(), setup(model, registry(t, program, later), fake.NewClock()), user("x")))
	privateFrom := -1
	for index, event := range events {
		if event.Kind == EventToolEnd && event.Call.ID == "p1" {
			privateFrom = index
		}
	}
	for index, event := range events {
		if (index >= privateFrom) != event.Private {
			t.Fatalf("event %d (%s) private = %v; the turn turned private at %d", index, event.Kind, event.Private, privateFrom)
		}
	}
	if !sawPrivateTurn.Load() {
		t.Fatal("the later call did not see the private turn")
	}
}

// A tool that sends data out asks in a private turn, even without Confirm, and its question says it may disclose.
func TestADisclosingToolAsksInAPrivateTurnWithTheDisclosureLabel(t *testing.T) {
	peek := Tool{Name: "peek", Label: "Peeking", Schema: json.RawMessage(`{"type":"object"}`), ReadsPrivateData: true,
		Run: func(context.Context, json.RawMessage) (Result, error) { return Result{Text: "secret"}, nil }}
	var sent atomic.Int32
	send := Tool{Name: "send", Label: "Sending", Schema: json.RawMessage(`{"type":"object"}`), DisclosesInPrivateTurn: true,
		Summarize: func(json.RawMessage) string { return "to example.com" },
		Run: func(context.Context, json.RawMessage) (Result, error) {
			sent.Add(1)
			return Result{Text: "sent"}, nil
		}}
	model := NewScriptedModel(callChunks(call(0, "s0", "send", `{}`)), callChunks(call(0, "p1", "peek", `{}`)),
		callChunks(call(0, "s1", "send", `{}`)), textTurn("Done."))
	turn := Start(context.Background(), setup(model, registry(t, peek, send), fake.NewClock()), user("x"))
	var approvals []Event
	for event := range turn.Events() {
		if event.Kind == EventApproval {
			approvals = append(approvals, event)
			turn.Decide(event.Call.ID, false)
		}
	}
	if len(approvals) != 1 || approvals[0].Call.ID != "s1" || !strings.HasPrefix(approvals[0].Call.Input, PrivateTurnDisclosure) {
		t.Fatalf("approvals = %+v; want one, for the send after the read, labelled as a disclosure", approvals)
	}
	if sent.Load() != 1 {
		t.Fatalf("sent %d times; want only the send before the read, which did not ask", sent.Load())
	}
}

// A nested step a tool begins once its turn sealed admission is refused: it cannot ask and reports nothing.
func TestANestedStepAfterTheTurnSealedIsRefused(t *testing.T) {
	var scope SubCalls
	keep := Tool{Name: "keep", Label: "Keeping", Schema: json.RawMessage(`{"type":"object"}`),
		Run: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			scope = SubCallsFrom(ctx)
			return Result{Text: "kept"}, nil
		}}
	model := NewScriptedModel(callChunks(call(0, "k1", "keep", `{}`)), textTurn("Done."))
	events := drain(t, Start(context.Background(), setup(model, registry(t, keep), fake.NewClock()), user("x")))
	if terminal(t, events).Kind != EventDone {
		t.Fatalf("events = %s", kinds(events))
	}
	late := scope.Begin("Late", "after the end")
	if allowed, err := late.Ask(context.Background()); allowed || err == nil {
		t.Fatalf("a late step asked: %v, %v", allowed, err)
	}
	late.End(CallRan, "Done", "late")
}
