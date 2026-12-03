package platform

import "context"

// AppLifecycleKind says whether an app process started or ended.
type AppLifecycleKind string

const (
	AppLaunched   AppLifecycleKind = "launched"
	AppTerminated AppLifecycleKind = "terminated"
)

// AppLifecycleEvent is one app process that started or ended. App names it by process ID, bundle ID and name; it
// never carries a path. Incarnation is the number the source gave the process when it first saw it: the start and
// end of one process carry the same, and two processes that reused one ID differ. It is unique while the source
// runs; a restarted source numbers again.
type AppLifecycleEvent struct {
	Kind        AppLifecycleKind
	App         WindowApp
	Incarnation uint64
}

// AppLifecycleChanges is the intent "tell me when an app starts or quits, as it happens". Platforms that cannot tell
// leave it nil in Ports, and the app.launched and app.terminated triggers are then never fired.
type AppLifecycleChanges interface {
	// Watch calls changed with each app that starts or ends after the watch starts, background and menu-bar apps
	// included, until ctx ends or the source stops. Apps already running when it starts are not reported as started,
	// but their end is. It returns nil only when ctx ended; any other return
	// means the source stopped and the caller may watch again. Calls to changed are sequential.
	Watch(ctx context.Context, changed func(AppLifecycleEvent)) error
}
