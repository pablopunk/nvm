package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// outcomeHost reports whether the action that began an outcome is still the palette's current one.
type outcomeHost struct {
	fakeHost
	current bool
}

func (h *outcomeHost) BeginActionOutcome() func(ok bool) bool {
	return func(bool) bool { return h.current }
}

func (h *outcomeHost) ActionCurrent() func() bool {
	return func() bool { return h.current }
}

type launchRun struct {
	in   api.Invocation
	done func(api.Result, *api.Failure)
}

func runWithLaunch(t *testing.T, host *outcomeHost, heard *[]bool, accepted *int) launchRun {
	t.Helper()
	var run launchRun
	deps := Deps{InvokeCommand: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) { run = launchRun{in, done} }}
	listener := RunListener{
		Accepted: func() { *accepted++ },
		Settled:  func(_ *api.Failure, owns bool) { *heard = append(*heard, owns) },
	}
	launch := api.LaunchContext{Reason: "command-line", Arguments: map[string]string{"n": "2"}}
	CommandActionWithLaunch(deps, "acme", api.Action{Kind: api.ActionRun, Ref: &api.ActionRef{ID: "greet"}}, launch, nil, listener).Run(host)
	if run.done == nil || run.in.Launch.Arguments["n"] != "2" || run.in.OnArgumentsAccepted == nil {
		t.Fatalf("invocation %+v", run.in)
	}
	return run
}

// The run hears whether the page it opened is still its own when it settles: after the user dismissed or reopened the
// palette while the run was pending, it is not, and a refusal must not close what the user sees now.
func TestArgumentRunSettlesWithOwnershipOfItsPage(t *testing.T) {
	var heard []bool
	accepted := 0
	refused := &api.Failure{Code: api.CodeArgumentsRefused, Message: "arguments refused"}

	replaced := &outcomeHost{current: true}
	run := runWithLaunch(t, replaced, &heard, &accepted)
	replaced.current = false
	run.done(api.Result{}, refused)

	kept := &outcomeHost{current: true}
	run = runWithLaunch(t, kept, &heard, &accepted)
	run.in.OnArgumentsAccepted()
	run.done(api.Result{}, refused)

	if len(heard) != 2 || heard[0] || !heard[1] || accepted != 1 {
		t.Fatalf("owns %v, accepted %d", heard, accepted)
	}
	if len(replaced.toasts) != 0 {
		t.Fatalf("a replaced page showed the refusal: %v", replaced.toasts)
	}
}

// A command the palette cannot start settles its listener at once instead of leaving the caller waiting.
func TestUnsupportedCommandSettlesItsListener(t *testing.T) {
	var settled []*api.Failure
	invoked := false
	deps := Deps{
		OperationsSupported: func([]api.Operation) bool { return false },
		InvokeCommand:       func(string, api.Invocation, func(api.Result, *api.Failure)) { invoked = true },
	}
	listener := RunListener{Settled: func(failure *api.Failure, owns bool) {
		if owns {
			t.Error("an unrun command claimed the palette page")
		}
		settled = append(settled, failure)
	}}
	action := api.Action{Kind: api.ActionRun, Ref: &api.ActionRef{ID: "greet"}, Requires: []api.Operation{"desktop.apps"}}
	if CommandRunnable(deps, action) {
		t.Fatal("an unsupported command reads as runnable")
	}
	CommandActionWithLaunch(deps, "acme", action, api.LaunchContext{Arguments: map[string]string{"n": "1"}}, nil, listener).Run(&fakeHost{})
	if invoked || len(settled) == 0 || settled[0] == nil {
		t.Fatalf("invoked=%v settled=%v", invoked, settled)
	}
}
