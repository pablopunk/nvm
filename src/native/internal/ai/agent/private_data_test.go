package agent

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// A call whose result is private ends with a private event, and every later call of the turn sees that the turn read
// private data.
func TestAPrivateResultMarksTheTurn(t *testing.T) {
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
	ends := eventsOf(events, EventToolEnd)
	if !ends[0].Private || ends[1].Private || !sawPrivateTurn.Load() {
		t.Fatalf("ends = %+v, later saw a private turn: %v", ends, sawPrivateTurn.Load())
	}
}
