package manager

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// acceptArgumentsOn checks a run's command arguments against the declarations of runtime, the very runtime that runs
// the command, asked right before the run. A lookup the caller made earlier may describe a load that was replaced
// since, so its answer is never trusted here. It returns the canonical arguments, or why nothing may run.
func (m *Manager) acceptArgumentsOn(ctx context.Context, id string, runtime runner, invocation api.Invocation, command bool) (map[string]string, *api.Failure) {
	if !command {
		return nil, &api.Failure{Code: api.CodeInvalid, Message: "only a command takes arguments; nothing ran"}
	}
	listed := m.commandsOf(ctx, runtimeTarget{id: id, runtime: runtime}, m.config.BudgetFor(protocol.MethodCommands))
	if listed.Failure != nil {
		return nil, listed.Failure
	}
	for _, declared := range listed.Commands {
		if declared.ID != invocation.Ref.ID {
			continue
		}
		accepted, err := declared.AcceptArguments(invocation.Launch.Arguments)
		if err != nil {
			return nil, &api.Failure{Code: api.CodeInvalid, Message: err.Error() + "; nothing ran"}
		}
		return accepted, nil
	}
	return nil, &api.Failure{Code: api.CodeNotFound, Message: "the extension no longer has this command; nothing ran"}
}
