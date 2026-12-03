package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// greetingBuiltIn declares one command with a number argument and echoes the arguments its handler receives.
type greetingBuiltIn struct{}

func (greetingBuiltIn) Manifest() api.Manifest {
	return api.Manifest{APIVersion: "1.0", Identity: api.Identity{ID: "nevermind.greeting", Title: "Greeting"}}
}

func (greetingBuiltIn) Commands(api.Context) ([]api.Command, error) {
	return []api.Command{{ID: "greet", Title: "Greet", Arguments: []api.CommandArgument{{Name: "times", Type: api.ArgumentNumber}}}}, nil
}

func (greetingBuiltIn) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	if in.Ref.ID == "mimic" {
		_, err := api.Command{ID: "mimic", Title: "Mimic"}.AcceptArguments(map[string]string{"x": "1"})
		return api.Result{}, err
	}
	times, _ := ctx.Launch().Argument("times")
	return api.Result{Toast: &api.Toast{Message: times}}, nil
}

func runGreeting(t *testing.T, args map[string]string) protocol.Response {
	t.Helper()
	response, err := New(greetingBuiltIn{}, fake.NewClock(), nil).Call(context.Background(), protocol.MethodRun, "",
		&api.Invocation{Ref: api.ActionRef{ID: "greet"}, Launch: api.LaunchContext{Arguments: args}})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// A built-in checks and canonicalizes arguments against its own commands before its handler runs.
func TestBuiltInRunChecksArgumentsAgainstItsOwnCommands(t *testing.T) {
	var result api.Result
	if response := runGreeting(t, map[string]string{"times": "2.50"}); response.Failure != nil || json.Unmarshal(response.Data, &result) != nil || result.Toast.Message != "2.5" {
		t.Fatalf("accepted run: %+v %s", response.Failure, response.Data)
	}
	for _, args := range []map[string]string{{"times": "two"}, {"other": "1"}} {
		if response := runGreeting(t, args); response.Failure == nil || response.Failure.Code != api.CodeArgumentsRefused {
			t.Errorf("%v: %+v", args, response.Failure)
		}
	}
}

func TestBuiltInHandlerCannotClaimThatNothingRan(t *testing.T) {
	response, err := New(greetingBuiltIn{}, fake.NewClock(), nil).Call(context.Background(), protocol.MethodRun, "", &api.Invocation{Ref: api.ActionRef{ID: "mimic"}})
	if err != nil || response.Failure == nil || response.Failure.Code != api.CodeInvalid {
		t.Fatalf("handler refusal: %+v %v", response.Failure, err)
	}
}

func TestBuiltInReportsOneOutcomePerRun(t *testing.T) {
	runner := New(greetingBuiltIn{}, fake.NewClock(), nil)
	outcomeOf := func(args map[string]string) []protocol.ArgumentsOutcome {
		var heard []protocol.ArgumentsOutcome
		ctx := protocol.WithArgumentsOutcome(context.Background(), func(o protocol.ArgumentsOutcome) { heard = append(heard, o) })
		_, _ = runner.Call(ctx, protocol.MethodRun, "", &api.Invocation{Ref: api.ActionRef{ID: "greet"}, Launch: api.LaunchContext{Arguments: args}})
		return heard
	}
	if heard := outcomeOf(map[string]string{"times": "2"}); len(heard) != 1 || !heard[0].Accepted {
		t.Fatalf("accepted run heard %+v", heard)
	}
	if heard := outcomeOf(map[string]string{"times": "two"}); len(heard) != 1 || heard[0].Accepted || heard[0].Failure.Code != api.CodeArgumentsRefused {
		t.Fatalf("refused run heard %+v", heard)
	}
}
