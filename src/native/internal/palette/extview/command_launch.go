package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CommandActionWithLaunch is CommandActionFor for a run that says why it started and carries command line arguments.
// listener hears that the extension accepted the arguments and how the run settled. Such a run neither shows nor
// stores the command's cached view, since that view belongs to its plain run.
func CommandActionWithLaunch(deps Deps, extID string, action api.Action, launch api.LaunchContext, initial *api.View, listener RunListener) search.Action {
	s := NewSession(deps, extID, api.View{})
	s.viewIntent = false
	return s.commandAction(action, initial, commandLaunch{context: launch, listener: listener})
}

// RunListener hears one command run with arguments. Accepted runs off the UI thread when the extension accepted the
// arguments and its handler starts. Settled runs on the UI thread with the run's failure (nil on success); owns is
// false when the palette page the run opened was dismissed or replaced meanwhile, so it is no longer the run's to close.
type RunListener struct {
	Accepted func()
	Settled  func(failure *api.Failure, owns bool)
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
