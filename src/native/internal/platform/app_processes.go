package platform

import (
	"context"
	"strconv"
)

// AppProcess is one running instance of an app, identified well enough that a later process reusing its ID is never
// taken for it: its process ID, the program it runs and when it started, in the system's own units. AppPath is the
// installed app it runs from, such as a macOS bundle.
type AppProcess struct {
	PID        int
	Executable string
	Started    string
	AppPath    string
	// BundleID is the app's bundle identifier, and BundleFile the identity of its bundle on disk (device and file
	// number). The final check of a force quit compares both, so a bundle replaced while the user was asked is refused.
	BundleID   string
	BundleFile string
}

// Key is the process's identity as one string.
func (p AppProcess) Key() string {
	return strconv.Itoa(p.PID) + "|" + p.Executable + "|" + p.Started + "|" + p.AppPath + "|" + p.BundleID + "|" + p.BundleFile
}

// Complete reports whether the process carries every identity field. A process missing one cannot be checked again,
// so it is never offered for a force quit.
func (p AppProcess) Complete() bool {
	return p.PID > 1 && p.Executable != "" && p.Started != "" && p.AppPath != "" && p.BundleID != "" && p.BundleFile != ""
}

// AppProcesses is the intent "force quit exactly the app processes the user saw". Running is the one snapshot of every
// app instance the system can attribute to an installed app, Nevermind left out; the Force Quit list and each force
// quit read it. ForceQuit ends one instance only while it is still that instance, checked through the system's own
// handle on it. A system that cannot attribute processes to apps positively answers ErrUnsupported, and force quit is
// then unavailable there rather than guessed.
type AppProcesses interface {
	Running(ctx context.Context) ([]AppProcess, error)
	// ForceQuit ends process at once. An instance that ended or is no longer the same one answers ErrNotFound.
	ForceQuit(ctx context.Context, process AppProcess) error
}
