package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CommandActionWithLaunch is CommandActionFor for a run that says why it started and carries command line arguments.
// settled, when set, hears the run's failure (nil on success) first, even when the palette was dismissed meanwhile.
// Such a run neither shows nor stores the command's cached view, since that view belongs to its plain run.
func CommandActionWithLaunch(deps Deps, extID string, action api.Action, launch api.LaunchContext, initial *api.View, settled func(*api.Failure)) search.Action {
	s := NewSession(deps, extID, api.View{})
	s.viewIntent = false
	return s.commandAction(action, initial, commandLaunch{context: launch, settled: settled})
}

// commandLaunch is the launch context of a command run and who hears how it settled.
type commandLaunch struct {
	context api.LaunchContext
	settled func(*api.Failure)
}

// carriesArguments reports whether the route's run passes command arguments.
func (r route) carriesArguments() bool {
	return len(r.launch.Arguments) != 0
}
