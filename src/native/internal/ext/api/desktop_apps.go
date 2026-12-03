package api

// App is an installed application. ID is the platform identifier (bundle id on macOS); show Name.
type App struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	FirstSeenMs int64  `json:"firstSeenMs,omitempty"`
}

// QuitResult says what a quit request found and did to one app. WasRunning is false when the app had no live process,
// so there was nothing to quit. Quit is true when the request left the app with no live process. Killed is true when
// the app was force quit; a plain Quit never kills, so an app that stays to save is left running with Quit false.
type QuitResult struct {
	WasRunning bool `json:"wasRunning"`
	Quit       bool `json:"quit"`
	Killed     bool `json:"killed"`
}

// MaxRunningPaths bounds one Running call: the apps a palette list asks about at once.
const MaxRunningPaths = 30

// Apps lists, launches and controls applications from the host index. Every path must name an app the index lists;
// any other path is refused, so an extension cannot act on an arbitrary binary. A path is the app's launch target as
// the index lists it: an absolute file path, or on Windows a shell:AppsFolder item, which must match exactly. While the
// index has no listing yet, every call that reads it fails as unavailable; ask again shortly.
//
// Desktop effects follow the host's execution policy, which the extension cannot change. An effect that may lose the
// user's work, ForceQuit and QuitAll, asks the user in the palette before each call: the question names the exact
// effect and its target, which for ForceQuit is the app's live processes. The call ends exactly those processes, and
// only if the host finds them unchanged after the answer. Such a call fails with a permission failure when the user
// declines, when the target changed while the question showed, and in background work: a job (Run now included), a
// trigger, a scheduled run, a view refresh, a follow-up action, a search, a load or a render. Do not ask again in the
// extension; call the effect from the action the user chose. Quit and Hide never ask and run in the background too.
type Apps interface {
	// Frontmost names the app in front. ID is its bundle id (its window class on X11). Path is set when the installed
	// index lists the app, which is the path Icon takes; it is empty otherwise.
	Frontmost() (App, error)
	Launch(path string) error
	// List returns the apps the host index lists as palette rows, one per name, with the time each was first seen,
	// at most 500.
	List() ([]App, error)
	// Search returns every install whose name contains query, ignoring case, two installs of one name included, with
	// the apps named exactly query first. It searches the whole index before it keeps at most 500.
	Search(query string) ([]App, error)
	Icon(path string) (dataURL string, found bool, err error)
	// Running returns the paths among paths whose app has a live process, in request order. It asks at most
	// MaxRunningPaths paths. Paths the index does not list are never running.
	Running(paths []string) ([]string, error)
	// Quit asks the app to quit. On macOS the app is asked itself, so it may decline, for example to save first; the
	// result says whether it went within the grace period. Elsewhere its processes are signalled.
	Quit(path string) (QuitResult, error)
	// ForceQuittable lists the running apps ForceQuit can end: those whose processes the host can tell apart from every
	// other app's. Nevermind is never listed. Offer force quit from this list, not from Running. The built-in Force Quit
	// command offers it, so the extension reference leaves it out.
	//apiref:hidden
	ForceQuittable() ([]App, error)
	// ForceQuit ends the app's running processes at once, without asking the app. The host asks the user first, each
	// time, listing every process, and refuses it in a run nobody started by hand. Only a system that ties each process
	// to its app for certain offers it, macOS today; elsewhere it answers ErrNotAvailable.
	ForceQuit(path string) (QuitResult, error)
	// QuitAll asks every running app to quit except Nevermind and the desktop's own apps. It needs the apps.control
	// declaration as well as desktop.apps. The host asks the user first, each time, and refuses it in a run nobody
	// started by hand. It returns the apps it asked.
	QuitAll() ([]App, error)
	// Hide hides the app's windows. Platform: macOS only (see PlatformOperations). An extension whose source calls it
	// is not run on another OS.
	Hide(path string) error
	// UninstallReview reviews what uninstalling the app at path would move. Token names the review for UninstallTrash.
	UninstallReview(path string) (UninstallReview, error)
	// UninstallTrash moves the review's items with these IDs to the Trash, checking each one again first.
	UninstallTrash(token string, ids []string) (UninstallResult, error)
}

// UninstallReview is an uninstall review: its candidates and notes about them.
type UninstallReview struct {
	Token   string          `json:"token,omitempty"`
	Ready   bool            `json:"ready"`
	Message string          `json:"message,omitempty"`
	Notes   []string        `json:"notes,omitempty"`
	Items   []UninstallItem `json:"items,omitempty"`
}

// UninstallItem is a candidate of an uninstall review.
type UninstallItem struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Reason   string `json:"reason,omitempty"`
	Selected bool   `json:"selected"`
}

// UninstallResult says what a Trash run moved; Status is complete, partial or failed.
type UninstallResult struct {
	Status      string               `json:"status"`
	TrashFolder string               `json:"trashFolder,omitempty"`
	Moved       []string             `json:"moved,omitempty"`
	Untouched   []UninstallUntouched `json:"untouched,omitempty"`
}

// UninstallUntouched is a selected item a Trash run left in place.
type UninstallUntouched struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}
