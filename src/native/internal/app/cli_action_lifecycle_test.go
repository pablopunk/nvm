package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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
	if r.Outcome != actioncli.Failed || probe.ran.Load() != 0 {
		t.Fatalf("the manager's current requirement was not applied: %+v, ran %d", r, probe.ran.Load())
	}

	stale.command.Requires = []api.Operation{api.OperationNetworkFetch}
	probe.requires.Store(false)
	m.InvalidateCommands("nevermind.requiring-probe")
	m.Commands(ctx)
	r = awaitArgumentRun(ctx, p.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "Ada"}), 5*time.Second)
	if r.Outcome != actioncli.Opened {
		t.Fatalf("a stale table requirement refused the run: %+v", r)
	}
}
