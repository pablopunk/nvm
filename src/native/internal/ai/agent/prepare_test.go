package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// preparingEcho is a confirming tool that resolves its target before the question and counts the prepared runs.
func preparingEcho(runs, prepared *atomic.Int32) Tool {
	tool := confirmingEcho(runs)
	tool.Prepare = func(_ context.Context, args json.RawMessage) (Prepared, error) {
		var in struct{ Text string }
		_ = json.Unmarshal(args, &in)
		if in.Text == "ambiguous" {
			return Prepared{}, errors.New("several targets match")
		}
		return Prepared{Input: "Resolved " + in.Text, Target: in.Text, Run: func(context.Context, json.RawMessage) (Result, error) {
			prepared.Add(1)
			return Result{Text: "ran the resolved target"}, nil
		}}, nil
	}
	return tool
}

// The question shows what the tool resolved, and the allowed call runs the resolved record, not a fresh lookup.
func TestTheQuestionShowsAndTheRunUsesThePreparedTarget(t *testing.T) {
	var runs, prepared atomic.Int32
	model := NewScriptedModel(callChunks(call(0, "d1", "delete", `{"text":"safari"}`)), textTurn("Done."))
	events := answering(t, Start(context.Background(), setup(model, registry(t, preparingEcho(&runs, &prepared)), fake.NewClock()), user("x")), true)
	approvals := eventsOf(events, EventApproval)
	if len(approvals) != 1 || approvals[0].Call.Input != "Resolved safari" {
		t.Fatalf("approvals = %+v; want one showing the resolved target", approvals)
	}
	if runs.Load() != 0 || prepared.Load() != 1 {
		t.Fatalf("the tool's own run ran %d times and the prepared one %d; want only the prepared one", runs.Load(), prepared.Load())
	}
}

// A call whose target cannot be resolved to one record fails before the user is asked.
func TestAnUnresolvedTargetFailsWithoutAsking(t *testing.T) {
	var runs, prepared atomic.Int32
	model := NewScriptedModel(callChunks(call(0, "d1", "delete", `{"text":"ambiguous"}`)), textTurn("Okay."))
	events := answering(t, Start(context.Background(), setup(model, registry(t, preparingEcho(&runs, &prepared)), fake.NewClock()), user("x")), true)
	if approvals := len(eventsOf(events, EventApproval)); approvals != 0 || runs.Load()+prepared.Load() != 0 {
		t.Fatalf("asked %d times and ran %d; want no question and no run", approvals, runs.Load()+prepared.Load())
	}
	if end := eventsOf(events, EventToolEnd)[0]; end.Status != CallFailed {
		t.Fatalf("the call ended %+v; want failed", end)
	}
}

// queuedCallEngine delivers a tool call it had queued only after the turn was stopped, as the pi host may.
type queuedCallEngine struct {
	call   backend.ToolCall
	status CallStatus
}

func (e *queuedCallEngine) Run(ctx context.Context, run ExternalRun, _ []backend.Message) error {
	<-ctx.Done()
	_, e.status = run.RunCall(e.call)
	return ctx.Err()
}

// A call an external engine delivers after Stop is never asked about or run, whether its tool confirms or not.
func TestACallDeliveredAfterStopNeverRuns(t *testing.T) {
	for _, name := range []string{"echo", "delete"} {
		var runs atomic.Int32
		engine := &queuedCallEngine{call: backend.ToolCall{ID: "q1", Type: "function", Function: backend.ToolFunction{Name: name, Arguments: `{"text":"x"}`}}}
		s := setup(NewScriptedModel(), registry(t, echoTool(&runs), confirmingEcho(&runs)), fake.NewClock())
		turn := StartExternal(context.Background(), s, engine, user("x"))
		turn.Cancel()
		events := answering(t, turn, true)
		if approvals := len(eventsOf(events, EventApproval)); approvals != 0 || runs.Load() != 0 {
			t.Fatalf("%s: asked %d times and ran %d after Stop; want neither", name, approvals, runs.Load())
		}
		if engine.status != CallCancelled {
			t.Fatalf("%s: the queued call ended %q; want cancelled", name, engine.status)
		}
	}
}

// stuckPrepare is a confirming tool whose Prepare waits until its context ends, as a lookup that stopped answering does
// once the safety cap or Stop cancels it. returned closes once Prepare gave up.
func stuckPrepare(runs *atomic.Int32) (tool Tool, returned <-chan struct{}) {
	done := make(chan struct{})
	tool = confirmingEcho(runs)
	tool.Prepare = func(ctx context.Context, _ json.RawMessage) (Prepared, error) {
		defer close(done)
		<-ctx.Done()
		return Prepared{}, ctx.Err()
	}
	return tool, done
}

// returnedBy reports whether returned closed, so no Prepare goroutine outlives its call.
func returnedBy(returned <-chan struct{}) bool {
	select {
	case <-returned:
		return true
	default:
		return false
	}
}

// A Prepare that never answers is cancelled at PrepareTimeout: its call fails with a tool error, unasked, the lookup
// itself stops, and the turn goes on to its end instead of answering with nothing to answer.
func TestABlockedPrepareTimesOutAndTheTurnEnds(t *testing.T) {
	var runs atomic.Int32
	tool, returned := stuckPrepare(&runs)
	clock := fake.NewClock()
	model := NewScriptedModel(callChunks(call(0, "d1", "delete", `{"text":"x"}`)), textTurn("It did not get ready."))
	turn := Start(context.Background(), setup(model, registry(t, tool), clock), user("x"))
	collected := make(chan []Event, 1)
	go func() { collected <- answering(t, turn, true) }()
	clock.AwaitTimerDueIn(PrepareTimeout)
	clock.Advance(PrepareTimeout)
	events := <-collected
	if approvals := len(eventsOf(events, EventApproval)); approvals != 0 || runs.Load() != 0 {
		t.Fatalf("asked %d times and ran %d; want no question and no run", approvals, runs.Load())
	}
	end := eventsOf(events, EventToolEnd)
	if len(end) != 1 || end[0].Status != CallFailed || !strings.Contains(end[0].Result, "could not get ready") {
		t.Fatalf("the call ended %+v; want one failure that says it did not get ready", end)
	}
	if last := events[len(events)-1]; last.Kind != EventDone {
		t.Fatalf("the turn ended with %+v; want done", last)
	}
	if !returnedBy(returned) {
		t.Fatal("the Prepare still runs after its call failed")
	}
}

// Stop during a Prepare cancels the lookup itself, and the call ends cancelled, unasked.
func TestStopCancelsARunningPrepare(t *testing.T) {
	var runs atomic.Int32
	tool, returned := stuckPrepare(&runs)
	clock := fake.NewClock()
	model := NewScriptedModel(callChunks(call(0, "d1", "delete", `{"text":"x"}`)))
	turn := Start(context.Background(), setup(model, registry(t, tool), clock), user("x"))
	collected := make(chan []Event, 1)
	go func() { collected <- answering(t, turn, true) }()
	clock.AwaitTimerDueIn(PrepareTimeout)
	turn.Cancel()
	events := <-collected
	end := eventsOf(events, EventToolEnd)
	if len(end) != 1 || end[0].Status != CallCancelled || len(eventsOf(events, EventApproval)) != 0 {
		t.Fatalf("the call ended %+v; want cancelled, unasked", end)
	}
	if !returnedBy(returned) {
		t.Fatal("the Prepare still runs after Stop")
	}
}
