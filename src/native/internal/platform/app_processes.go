package platform

import (
	"context"
	"strconv"
)

// AppProcess is one live process of an app, identified well enough that a later process reusing its ID is never taken
// for it: its process ID, the program it runs and when it started, in the system's own units.
type AppProcess struct {
	PID        int
	Executable string
	Started    string
}

// Key is the process's identity as one string.
func (p AppProcess) Key() string {
	return strconv.Itoa(p.PID) + "|" + p.Executable + "|" + p.Started
}

// Complete reports whether the process carries every identity field. A process missing one cannot be checked again,
// so it is never offered for a force quit.
func (p AppProcess) Complete() bool {
	return p.PID > 1 && p.Executable != "" && p.Started != ""
}

// AppTarget names an installed app: its bundle or desktop entry path, and the programs its launcher runs, as written
// there. The system resolves the programs to the files its processes run.
type AppTarget struct {
	Path     string
	Programs []string
	// Arguments are the arguments the launcher passes its program, as written. Where the system matches processes by
	// the file they run, every process of that file must have been started with them, or the program is a shared
	// launcher, such as an interpreter, and the app's processes cannot be told apart.
	Arguments []string
}

// AppProcesses is the intent "force quit exactly the app processes the user saw". Instances lists an app's live
// processes; ForceQuit ends one of them only while it is still that process, checked through a handle that keeps its ID
// from being reused before the signal. A system without such a handle answers ErrUnsupported, and force quit is then
// unavailable rather than signalling a number.
type AppProcesses interface {
	Instances(ctx context.Context, app AppTarget) ([]AppProcess, error)
	// ForceQuit ends process at once. A process that ended or is no longer the same one answers ErrNotFound.
	ForceQuit(ctx context.Context, process AppProcess) error
}
