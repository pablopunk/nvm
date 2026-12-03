package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// heldUI keeps UI callbacks until the test runs them, as a busy main thread would.
type heldUI struct{ queued []func() }

func (q *heldUI) Update(fn func()) { q.queued = append(q.queued, fn) }

// A request whose caller gave up before the UI thread took it is never routed: the answer that nothing ran stays true
// when the late callback runs.
func TestAnExpiredRequestIsNeverRoutedByALateUICallback(t *testing.T) {
	queue := &heldUI{}
	p := &App{uiQueue: queue}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	routed := false
	r := p.routeActionCommand(ctx, func() routedActionCommand {
		routed = true
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Started}}
	})
	if r.response.Outcome != actioncli.Failed {
		t.Fatalf("expired request answered %+v", r.response)
	}
	for _, fn := range queue.queued {
		fn()
	}
	if routed {
		t.Fatal("the late UI callback routed a request its caller was told never ran")
	}
}

// requiringProbe is a built-in view command whose declared requirement the test changes after the palette's table
// was built.
type requiringProbe struct {
	requires *atomic.Bool
	ran      *atomic.Int32
}

func (requiringProbe) Manifest() api.Manifest {
	return api.Manifest{APIVersion: "1.0", Identity: api.Identity{ID: "nevermind.requiring-probe", Title: "Requiring probe"}}
}

func (p requiringProbe) Commands(api.Context) ([]api.Command, error) {
	command := api.Command{ID: "greet", Title: "Greet", Arguments: []api.CommandArgument{{Name: "name"}}}
	if p.requires.Load() {
		command.Requires = []api.Operation{api.OperationNetworkFetch}
	}
	return []api.Command{command}, nil
}

func (p requiringProbe) RunAction(api.Context, api.Invocation) (api.Result, error) {
	p.ran.Add(1)
	return api.Result{Toast: &api.Toast{Message: "greeted"}}, nil
}

// The manager decides requirements from the command's current declaration when it admits the run; the palette's
// table copy is not consulted. This manager has no network, so network.fetch is unavailable.
func TestRequirementsAreReadFromTheManagersCurrentDeclaration(t *testing.T) {
	probe := requiringProbe{requires: new(atomic.Bool), ran: new(atomic.Int32)}
	p := goldenPalette(t)
	p.Attach(&testWindow{})
	// The palette finishes a run on the UI thread, as the app's main-thread queue does, never on the run's goroutine.
	// The answer under test comes from the run's reported outcome, not from that finish, so the queued UI work is left
	// unrun: draining it would also run unrelated UI work that opens real windows.
	p.uiQueue = &queuedWindow{}
	m := newManagerWithApps(t, []api.Extension{probe}, nil, nil, p.appsvc, extensionPorts{})
	p.exts.mgr.Store(m)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	actionID := "extension:nevermind.requiring-probe:greet"
	m.CommandsStarted(ctx)
	stale, ok := p.extensionShortcutCommand(actionID)
	if !ok {
		t.Fatal("greet is not listed")
	}

	probe.requires.Store(true)
	m.InvalidateCommands("nevermind.requiring-probe")
	m.Commands(ctx)
	r := awaitArgumentRun(ctx, p.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "Ada"}), 5*time.Second)
	p.settleExtensionCalls()
	if r.Outcome != actioncli.Failed || probe.ran.Load() != 0 {
		t.Fatalf("the manager's current requirement was not applied: %+v, ran %d", r, probe.ran.Load())
	}

	stale.command.Requires = []api.Operation{api.OperationNetworkFetch}
	probe.requires.Store(false)
	m.InvalidateCommands("nevermind.requiring-probe")
	m.Commands(ctx)
	r = awaitArgumentRun(ctx, p.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "Ada"}), 5*time.Second)
	p.settleExtensionCalls()
	if r.Outcome != actioncli.Opened {
		t.Fatalf("a stale table requirement refused the run: %+v", r)
	}
}

// A cold lookup still reads the declaration of the runtime the run dispatches to: a command that requires an operation
// this system lacks is refused before admission, so nothing runs and the command line exits 4.
func TestAColdLookupRefusesACommandThatNeedsAnUnavailableOperation(t *testing.T) {
	probe := requiringProbe{requires: new(atomic.Bool), ran: new(atomic.Int32)}
	probe.requires.Store(true)
	m := newManagerWithApps(t, []api.Extension{probe}, nil, nil, nil, extensionPorts{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	outcomes := make(chan protocol.ArgumentsOutcome, 1)
	invocation := api.Invocation{Ref: api.ActionRef{ID: "greet"}, Launch: api.LaunchContext{Arguments: map[string]string{"name": "Ada"}},
		OnArgumentsOutcome: func(accepted bool, failure *api.Failure) {
			outcomes <- protocol.ArgumentsOutcome{Accepted: accepted, Failure: failure}
		}}
	_, failure, err := m.RunCommand(ctx, "nevermind.requiring-probe", invocation)
	if err != nil || failure == nil || probe.ran.Load() != 0 {
		t.Fatalf("cold run: %+v %v, ran %d", failure, err, probe.ran.Load())
	}
	routed := routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, outcomes: outcomes}
	if r := awaitArgumentRun(ctx, routed, time.Second); r.Outcome != actioncli.Failed {
		t.Fatalf("answer %+v, want a definite failure", r)
	}
}

// A UI callback that runs once its caller's context ended cannot claim the request, even before the caller drops it.
func TestAClaimNeverWinsAfterExpiry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handoff := &uiHandoff{}
	if handoff.take(ctx) {
		t.Fatal("an expired request was claimed")
	}
	if !handoff.drop() {
		t.Fatal("the caller could not report that nothing ran")
	}
}

// An outcome reported by the time the wait ends decides the answer, whichever the select picked.
func TestAnOutcomeThatArrivedInTimeIsNeverUnconfirmed(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for range 200 {
		outcomes := make(chan protocol.ArgumentsOutcome, 1)
		outcomes <- protocol.ArgumentsOutcome{Accepted: true}
		routed := routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, outcomes: outcomes}
		if r := awaitArgumentRun(ended, routed, 0); r.Outcome != actioncli.Opened {
			t.Fatalf("answer %+v", r)
		}
	}
}
