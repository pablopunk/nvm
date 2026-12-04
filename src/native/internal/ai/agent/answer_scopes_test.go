package agent

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// scopedStepTool asks one nested question offering scopes and reports the answer it got in its result.
func scopedStepTool(scopes []AnswerScope) Tool {
	return Tool{
		Name: "act", Label: "Acting", Schema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Timeout: -1,
		Run: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			step := SubCallsFrom(ctx).Begin("Calling", "Call it").(ScopedSubCall)
			answer, err := step.AskScoped(ctx, scopes)
			if err != nil {
				step.End(CallCancelled, "Stopped", "")
				return Result{}, err
			}
			step.End(CallRan, "Answered", "")
			return Result{Text: string(answer.Scope), Outcome: "Done", Failed: !answer.Allowed}, nil
		},
	}
}

// TestAQuestionTakesOnlyTheLastingAnswersItOffered: the approval event carries the offered scopes, an answer with
// a scope the question did not offer is refused and leaves it waiting, and an offered one reaches the tool.
func TestAQuestionTakesOnlyTheLastingAnswersItOffered(t *testing.T) {
	offered := []AnswerScope{AnswerForChat, AnswerAlways}
	model := NewScriptedModel(callChunks(call(0, "p1", "act", `{}`)), textTurn("Done."))
	turn := Start(context.Background(), setup(model, registry(t, scopedStepTool(offered)), fake.NewClock()), user("x"))
	var events []Event
	for event := range turn.Events() {
		events = append(events, event)
		if event.Kind != EventApproval {
			continue
		}
		if !reflect.DeepEqual(event.Call.Scopes, offered) {
			t.Errorf("the question offers %v, want %v", event.Call.Scopes, offered)
		}
		if turn.DecideAnswer(event.Call.ID, Answer{Allowed: true, Scope: "forever"}) {
			t.Error("an answer the question did not offer was taken")
		}
		if !turn.DecideAnswer(event.Call.ID, Answer{Allowed: true, Scope: AnswerAlways}) {
			t.Error("the offered answer was refused")
		}
	}
	if end := eventsOf(events, EventToolEnd)[1]; end.Result != string(AnswerAlways) || end.Status != CallRan {
		t.Fatalf("the tool got %+v, want the always answer", end)
	}
}

// TestPrivateReadsRememberTheirSource: data read only from one source is no secret to it; any other source, or a read
// with none, makes the turn private to every source.
func TestPrivateReadsRememberTheirSource(t *testing.T) {
	var private PrivateData
	if !private.ReadOnlyFrom("x") || private.WasRead() {
		t.Fatal("a turn that read nothing is private")
	}
	private.MarkReadFrom("x")
	if !private.WasRead() || !private.ReadOnlyFrom("x") || private.ReadOnlyFrom("y") {
		t.Fatal("a read from x must be private to everything but x")
	}
	private.MarkReadFrom("y")
	if private.ReadOnlyFrom("x") || private.ReadOnlyFrom("y") {
		t.Fatal("reads from x and y are private to both")
	}
	var unsourced PrivateData
	unsourced.MarkReadFrom()
	if unsourced.ReadOnlyFrom("x") {
		t.Fatal("a read with no source is private to every source")
	}
}

// TestPrivateReadsListTheirSources: the named sources come back once each and sorted, with whether a read had none.
func TestPrivateReadsListTheirSources(t *testing.T) {
	var private PrivateData
	if sources, unsourced := private.Sources(); sources != nil || unsourced {
		t.Fatalf("a turn that read nothing lists %v, %v", sources, unsourced)
	}
	private.MarkReadFrom("y", "x")
	private.MarkReadFrom("x")
	if sources, unsourced := private.Sources(); strings.Join(sources, ",") != "x,y" || unsourced {
		t.Fatalf("sources = %v, %v; want x,y and every read named", sources, unsourced)
	}
	private.MarkRead()
	if _, unsourced := private.Sources(); !unsourced {
		t.Fatal("a read with no source is not reported")
	}
}
