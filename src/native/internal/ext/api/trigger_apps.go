package api

// AppEventKind says whether an app started or quit.
type AppEventKind string

const (
	AppEventLaunched   AppEventKind = "launched"
	AppEventTerminated AppEventKind = "terminated"
)

// MaxLaunchApps bounds Launch.AppEvents. A burst with more events keeps the newest.
const MaxLaunchApps = 50

// AppEvent is one app process that started or quit (app.launched, app.terminated), regular, background or menu-bar.
// Apps running when the watch starts are not reported as launched; their quit is. ID is the bundle id, PID the
// process id. Handle names this one process while the host watches: its launch and quit share it, a new process gets
// another even with a reused PID, and it carries no data about the app; if the watch restarts, a later quit may carry
// a new handle. No event carries a path. Bursts run the command once (one second debounce unless DebounceMs is set);
// events arriving during a run join the next one. Events are listed in the order the system reported them; within one
// report, quits come before launches, each by PID. The newest MaxLaunchApps are kept.
type AppEvent struct {
	Kind   AppEventKind `json:"kind"`
	ID     string       `json:"id,omitempty"`
	Name   string       `json:"name,omitempty"`
	PID    int          `json:"pid,omitempty"`
	Handle string       `json:"handle"`
	AtMs   int64        `json:"atMs"`
}
