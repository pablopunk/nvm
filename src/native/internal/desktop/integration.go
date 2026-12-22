package desktop

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Integration is what an adapter does for the app. Hotkeys, Active, Name and Commands answer at once on the UI thread;
// the rest may probe the desktop and runs off it.
type Integration interface {
	// Name is the desktop's name as users write it.
	Name() string
	// Active reports whether this desktop needs to hear about the shortcuts. None does not.
	Active() bool
	// Hotkeys wraps the system's hotkey port, so a shortcut the desktop runs itself is not bound twice. onChange runs
	// after the bound set changes.
	Hotkeys(system platform.Hotkeys, onChange func()) platform.Hotkeys
	// Sync brings the desktop in line with what the app wants. It does nothing when that already holds.
	Sync(ctx context.Context, desired Desired) (Outcome, error)
	// UserBindRunsAction reports whether the user's own desktop config has a key that runs a Nevermind action.
	UserBindRunsAction(ctx context.Context, actionID string) bool
	// Commands are the palette commands this desktop adds, found by search only.
	Commands() []Command
}

// Host is what the app lends an adapter.
type Host struct {
	Getenv func(string) string
	// Home is the user's home folder and DataDir the app's machine-local one.
	Home, DataDir string
	// Run runs a program with the user's login PATH.
	Run func(ctx context.Context, name string, args ...string) (stdout []byte, exitCode int, err error)
	Now func() time.Time
}

// Identity is how a desktop runs and recognizes the app: the executable a binding runs, the app IDs of its windows, and
// the layer-shell namespaces of its panels.
type Identity struct {
	Executable string
	Classes    []string
	Namespaces []string
}

// Desired is what the app wants from the desktop: the key that toggles the palette, the key of every other action by
// action ID, and windows without the desktop's own border around them.
type Desired struct {
	Palette  string
	Actions  map[string]string
	Identity Identity
}

// Outcome is what a Sync led to.
type Outcome struct {
	// OwnershipChanged says the desktop started or stopped running the shortcuts, so the app must bind them again.
	OwnershipChanged bool
	// Problem is a short sentence for the user about a part that could not be done, or "".
	Problem string
}

// Command is a palette command an adapter adds.
type Command struct {
	ID, Title, Subtitle, Keywords, Icon string
	// Run does the work off the UI thread.
	Run func(ctx context.Context) CommandResult
}

// CommandResult is what a Command did.
type CommandResult struct {
	// Message is shown to the user.
	Message string
	// OwnershipChanged is as in Outcome.
	OwnershipChanged bool
	// Sync asks the app to bring the desktop in line again.
	Sync bool
}
