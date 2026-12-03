package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CommandActionWithLaunch is CommandActionFor for a run that says why it started and carries command line arguments.
// listener hears the run's outcome and when the palette settled it. Such a run neither shows nor
// stores the command's cached view, since that view belongs to its plain run.
func CommandActionWithLaunch(deps Deps, extID string, action api.Action, launch api.LaunchContext, initial *api.View, listener RunListener) search.Action {
	s := NewSession(deps, extID, api.View{})
	s.viewIntent = false
	return s.commandAction(action, initial, commandLaunch{context: launch, listener: listener})
}

// RunListener hears one command run with arguments. Outcome is the run's outcome as its request lifecycle reports
// it, once and off the UI thread; it is the only source of the caller's answer. Settled runs on the UI thread when the
// palette learns the result, with owns false when the page the run opened was dismissed or replaced meanwhile; it
// never decides an outcome.
type RunListener struct {
	Outcome func(accepted bool, failure *api.Failure)
	Settled func(failure *api.Failure, owns bool)
}

// commandLaunch is the launch context of a command run and who hears it.
type commandLaunch struct {
	context  api.LaunchContext
	listener RunListener
}

// carriesArguments reports whether the route's run passes command arguments.
func (r route) carriesArguments() bool {
	return len(r.launch.Arguments) != 0
}

// guardsOperations reports whether the palette checks the route's operation requirements itself. A run with arguments
// leaves that to the manager, which checks the command's current declaration when it admits the run and reports the
// outcome, so a stale palette copy can neither refuse it nor leave its caller without an answer.
func (r route) guardsOperations() bool {
	return !r.carriesArguments()
}
