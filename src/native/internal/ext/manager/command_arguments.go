package manager

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// refuseUncheckableArguments refuses command line arguments the extension process could not check: arguments on a
// run that is not a command, or arguments outside the bounds every command shares. The process that runs the command
// checks the rest against its own declarations, so the host forwards the values untouched.
func refuseUncheckableArguments(invocation api.Invocation, command bool) *api.Failure {
	if len(invocation.Launch.Arguments) == 0 {
		return nil
	}
	if !command {
		return &api.Failure{Code: api.CodeArgumentsRefused, Message: "arguments refused: only a command takes arguments"}
	}
	if err := invocation.Launch.CheckArgumentBounds(); err != nil {
		return &api.Failure{Code: api.CodeArgumentsRefused, Message: err.Error()}
	}
	return nil
}

// withArgumentsOutcomeOf returns ctx carrying the invocation's outcome hook, so the request lifecycle that runs it,
// and nothing else, reports how a run with arguments went.
func withArgumentsOutcomeOf(ctx context.Context, invocation api.Invocation) context.Context {
	hear := invocation.OnArgumentsOutcome
	if hear == nil || len(invocation.Launch.Arguments) == 0 {
		return ctx
	}
	return protocol.WithArgumentsOutcome(ctx, func(outcome protocol.ArgumentsOutcome) { hear(outcome.Accepted, outcome.Failure) })
}

// refuseBeforeAdmission is why a run must not reach its extension at all: a caller that already gave up, a command
// whose current declaration needs an operation this system lacks, or arguments no command could take. A run with
// arguments has its declaration checked against the runtime it dispatches to instead; see refuseUndeclaredRun. A refusal here
// is certain to have run nothing.
func (m *Manager) refuseBeforeAdmission(ctx context.Context, id string, invocation api.Invocation, command bool) *api.Failure {
	if err := ctx.Err(); err != nil && len(invocation.Launch.Arguments) != 0 {
		return &api.Failure{Code: api.CodeCancelled, Message: "the run was given up before it started"}
	}
	if command && len(invocation.Launch.Arguments) == 0 && !m.commandSupported(id, invocation.Ref.ID) {
		return &api.Failure{Code: api.CodeUnavailable, Message: "This command requires an operation unavailable on this system."}
	}
	return refuseUncheckableArguments(invocation, command)
}

// observeRefusal records a run refused before it started as refused, not failed.
func (m *Manager) observeRefusal(ctx context.Context) {
	if m.runObserver == nil {
		return
	}
	if _, finish := m.runObserver.BeginRun(ctx); finish != nil {
		finish(RunOutcomeRefused)
	}
}

// refuseUndeclaredRun checks a command run with arguments against the declaration of runtime, the runtime it is about
// to dispatch to, discovering that declaration on a cold lookup. A command the runtime does not list, or whose
// requirements this system lacks, is refused: an unknown declaration is never taken as allowed.
func (m *Manager) refuseUndeclaredRun(ctx context.Context, id string, runtime runner, commandID string) *api.Failure {
	target, ok := m.targetOfRuntime(id, runtime)
	if !ok {
		return &api.Failure{Code: api.CodeUnavailable, Message: "the extension changed before the run started"}
	}
	listed := m.commandsStarted(ctx, target)
	if listed.Failure != nil {
		return &api.Failure{Code: api.CodeUnavailable, Message: "the extension's commands are unavailable: " + listed.Failure.Message}
	}
	for _, declared := range listed.Commands {
		if declared.ID != commandID {
			continue
		}
		if !m.OperationsSupported(declared.Requires) {
			return &api.Failure{Code: api.CodeUnavailable, Message: "This command requires an operation unavailable on this system."}
		}
		return nil
	}
	return &api.Failure{Code: api.CodeNotFound, Message: "the extension does not list this command"}
}

// targetOfRuntime is the runnable target of extension id while its runtime is still runtime.
func (m *Manager) targetOfRuntime(id string, runtime runner) (runtimeTarget, bool) {
	for _, target := range m.runnableTargets() {
		if target.id == id && target.runtime == runtime {
			return target, true
		}
	}
	return runtimeTarget{}, false
}
