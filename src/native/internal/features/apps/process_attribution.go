package apps

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ErrUnattributableApp is a quit that cannot tell which processes are the app's, so it signals none.
var ErrUnattributableApp = errors.New("cannot tell which process is this app: it does not run in the session unit its " +
	"desktop launch gives it, for example because it was started from a terminal, so it was left running")

// ProcessMatcher picks the processes of one quit from the process table.
type ProcessMatcher func(list []platform.Process) []int

// ByName picks the processes named by names, as SignalablePIDs does. Only a caller that already confirmed the effect
// with the user, such as a force quit, may quit by name: a name never proves which app a process belongs to.
func ByName(names []string) ProcessMatcher {
	return func(list []platform.Process) []int { return SignalablePIDs(list, names, -1) }
}

// appProcesses picks the processes that are positively the app's. On Linux that is the process tree a desktop launch
// put in the systemd unit named for the app's desktop entry (app-[launcher-]<id>-<n>.scope,
// app-[launcher-]<id>[@<n>].service, or snap.<snap>.<app>-<uuid>.scope), by the exact, escaped desktop file ID, at any
// depth of the process's control group. Nevermind's own launches make such a unit too (see Shell.LaunchApp). The Exec line, a process name and a
// program path are never evidence: a shared runtime, a symlink to one, a wrapper or an env PATH can make any of them
// name another app's processes. Elsewhere the processes are picked by the app's name, as before.
func (s *Services) appProcesses(app App) (ProcessMatcher, error) {
	if s.platform != "linux" {
		names := s.ProcessNames(app)
		if len(names) == 0 {
			return nil, platform.ErrNotFound
		}
		return ByName(names), nil
	}
	id := platform.DesktopFileID(app.Path)
	if id == "" {
		return nil, ErrUnattributableApp
	}
	return inLaunchUnitOf(id), nil
}

// attributedQuitProcesses is appProcesses for a quit: on Linux, an app that appears to run, by the names the running
// status reads, while no process runs in its launch unit is refused rather than reported as not running.
func (s *Services) attributedQuitProcesses(app App) (ProcessMatcher, error) {
	match, err := s.appProcesses(app)
	if err != nil || s.platform != "linux" || s.Quitter == nil || s.Quitter.Processes == nil {
		return match, err
	}
	list, err := s.Quitter.Processes.List()
	if err != nil {
		return nil, err
	}
	if len(match(list)) == 0 && len(SignalablePIDs(list, s.ProcessNames(app), -1)) > 0 {
		return nil, ErrUnattributableApp
	}
	return match, nil
}

// inLaunchUnitOf picks the processes whose control group lies in a unit a desktop launch made for the desktop ID.
func inLaunchUnitOf(desktopID string) ProcessMatcher {
	return func(list []platform.Process) []int {
		var pids []int
		for _, process := range list {
			if platform.ControlGroupLaunchedDesktopID(process.ControlGroup, desktopID) {
				pids = append(pids, process.PID)
			}
		}
		return pids
	}
}
