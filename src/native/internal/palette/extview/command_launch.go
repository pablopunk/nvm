package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CommandActionWithLaunch is CommandActionFor for a run that says why it started and carries its accepted command
// arguments, such as a command line run of a view command. Such a run neither shows nor stores the command's cached
// view, since that view belongs to its plain run.
func CommandActionWithLaunch(deps Deps, extID string, action api.Action, launch api.LaunchContext, initial *api.View) search.Action {
	s := NewSession(deps, extID, api.View{})
	s.viewIntent = false
	return s.commandAction(action, initial, launch)
}

// carriesArguments reports whether the route's run passes command arguments.
func (r route) carriesArguments() bool {
	return len(r.launch.Arguments) != 0
}
