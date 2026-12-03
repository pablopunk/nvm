package platform

import "context"

// FrontmostChanges is the intent "tell me which app comes to the front, as it happens". Platforms that cannot tell
// leave it nil in Ports, and the app.frontmost.changed trigger is then never fired.
type FrontmostChanges interface {
	// Watch calls changed with the app in front when the watch starts, then with each app that comes to the front,
	// until ctx ends or the source stops. It returns nil only when ctx ended; any other return means the source
	// stopped and the caller may watch again. Calls to changed are sequential and may repeat the same app.
	Watch(ctx context.Context, changed func(WindowApp)) error
}
