package manager

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

type stateRunner struct{ state supervisor.State }

func (r stateRunner) Provides(string) bool      { return true }
func (r stateRunner) Status() supervisor.Status { return supervisor.Status{State: r.state} }
func (r stateRunner) Offers(method string) (supervisor.Status, bool) {
	return r.Status(), r.Provides(method)
}
func (r stateRunner) Start()                                                      {}
func (r stateRunner) Stop()                                                       {}
func (r stateRunner) Reset()                                                      {}
func (r stateRunner) WaitFor(context.Context, func(supervisor.Status) bool) error { return nil }
func (r stateRunner) Call(context.Context, string, string, *api.Invocation) (protocol.Response, error) {
	return protocol.Response{}, nil
}

// A known command must stay in the root while its extension's process is idle or restarting: what an extension
// declares does not depend on whether its process is up at this moment.
func TestKnownCommandsStayListedWhileTheirExtensionRestarts(t *testing.T) {
	for _, state := range []supervisor.State{supervisor.StateIdle, supervisor.StateStarting} {
		m := &Manager{entries: map[string]*entry{
			builtinKeyPrefix + "acme.walls": {builtin: true, runtime: stateRunner{state: state}, bundle: bundleWithID("acme.walls")},
		}}
		m.commands.seed("acme.walls", CommandResult{ExtensionID: "acme.walls", Commands: []api.Command{{ID: "online", Title: "Online Wallpapers"}}})
		got := m.CachedCommands()
		if len(got) != 1 || got[0].Commands[0].Title != "Online Wallpapers" {
			t.Fatalf("state %v: commands %v", state, got)
		}
	}
}

func bundleWithID(id string) bundle.Bundle { return bundle.Bundle{Manifest: api.Manifest{ID: id}} }

// An extension whose process is starting or reloading has no answer yet. It is reported as pending, so the trigger
// sync keeps its jobs instead of treating the reload as a removal; a running one is asked for its commands.
func TestStartingExtensionsAreReportedAsPending(t *testing.T) {
	m := &Manager{entries: map[string]*entry{
		builtinKeyPrefix + "acme.reloading": {builtin: true, runtime: stateRunner{state: supervisor.StateStarting}, bundle: bundleWithID("acme.reloading")},
		builtinKeyPrefix + "acme.idle":      {builtin: true, runtime: stateRunner{state: supervisor.StateIdle}, bundle: bundleWithID("acme.idle")},
		builtinKeyPrefix + "acme.running":   {builtin: true, runtime: stateRunner{state: supervisor.StateRunning}, bundle: bundleWithID("acme.running")},
	}}
	targets, pending := m.commandTargets()
	if len(pending) != 2 || pending[0].ExtensionID != "acme.idle" || pending[1].ExtensionID != "acme.reloading" {
		t.Fatalf("pending = %+v, want the idle and the reloading extensions", pending)
	}
	for _, result := range pending {
		if !result.Pending || len(result.Commands) != 0 || result.Failure != nil {
			t.Fatalf("result = %+v", result)
		}
	}
	if len(targets) != 1 || targets[0].id != "acme.running" {
		t.Fatalf("targets = %+v, want the running extension", targets)
	}
}

// restartedBetweenReads is a runtime whose child restarts right after its status is read on its own: Status says
// running, Provides then finds no child. Read together, it is starting and provides nothing.
type restartedBetweenReads struct{ stateRunner }

func (restartedBetweenReads) Status() supervisor.Status {
	return supervisor.Status{State: supervisor.StateRunning}
}
func (restartedBetweenReads) Provides(string) bool { return false }
func (restartedBetweenReads) Offers(string) (supervisor.Status, bool) {
	return supervisor.Status{State: supervisor.StateStarting}, false
}

// A runtime that restarts while the commands are collected is a target or pending, never neither, so the trigger sync
// never mistakes it for a removed extension.
func TestARuntimeThatRestartsMeanwhileIsTargetOrPending(t *testing.T) {
	m := &Manager{entries: map[string]*entry{
		builtinKeyPrefix + "acme.walls": {builtin: true, runtime: restartedBetweenReads{}, bundle: bundleWithID("acme.walls")},
	}}
	targets, pending := m.commandTargets()
	if len(targets) != 0 || len(pending) != 1 || pending[0].ExtensionID != "acme.walls" {
		t.Fatalf("targets %+v, pending %+v: want the restarting runtime pending", targets, pending)
	}
}
