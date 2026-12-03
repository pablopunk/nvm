package api

// AppEventKind says whether an app started or quit.
type AppEventKind string

const (
	AppEventLaunched   AppEventKind = "launched"
	AppEventTerminated AppEventKind = "terminated"
)

// MaxLaunchApps bounds Launch.Apps. A burst with more events keeps the newest.
const MaxLaunchApps = 50

// AppEvent is one app process that started or quit, as an app.launched or app.terminated trigger reports it.
//
// One event is one process of a regular or background app that the system's workspace reports: a second window of a
// running app is not a launch, and helper tools without an app bundle are not reported. Apps already running when the
// trigger starts watching are not reported as launched, but their quit is reported.
//
// Identity: ID is the bundle id, or empty for an app without one; Name is the display name. PID is the process id,
// which the system may reuse after the process ends. Handle names this one process for the rest of the Nevermind
// session: the launch and the quit of the same process carry the same Handle, and a new process of the same app gets
// another. Handle is opaque, carries no path or other data about the app, and means nothing in another session. No
// event carries the app's path, arguments or any of its content.
//
// Bursts: the host debounces each trigger (one second when DebounceMs is not set), so a burst such as the apps that
// open at login runs the command once. Events that arrive while the command runs are merged into its next run. Apps
// lists each event once, oldest first; when a burst has more than MaxLaunchApps events, the oldest are dropped.
type AppEvent struct {
	Kind   AppEventKind `json:"kind"`
	ID     string       `json:"id,omitempty"`
	Name   string       `json:"name,omitempty"`
	PID    int          `json:"pid,omitempty"`
	Handle string       `json:"handle"`
	AtMs   int64        `json:"atMs"`
}
