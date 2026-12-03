package manager

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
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
