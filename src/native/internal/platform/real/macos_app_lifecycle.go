package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// The types of the helper records that name an app that started or quit.
const (
	helperEventLaunched   = "launched"
	helperEventTerminated = "terminated"
)

// macAppLifecycle reports apps that start and quit from the Swift helper's view of the workspace's running apps, on
// the same helper stream as the front app.
type macAppLifecycle struct {
	subscribe helperLineSubscription
}

// Watch streams the helper's launch and termination records into changed until ctx ends or the helper stops.
func (m macAppLifecycle) Watch(ctx context.Context, changed func(platform.AppLifecycleEvent)) error {
	return m.subscribe(ctx, func(line []byte) {
		if event, ok := parseAppLifecycleRecord(line); ok {
			changed(event)
		}
	})
}

// parseAppLifecycleRecord reads one helper line as an app that started or quit. Lines of other types, unreadable
// lines and records that name no app are skipped.
func parseAppLifecycleRecord(line []byte) (platform.AppLifecycleEvent, bool) {
	record, ok := parseHelperEventRecord(line)
	if !ok {
		return platform.AppLifecycleEvent{}, false
	}
	switch record.Type {
	case helperEventLaunched:
		return platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: record.app(), LaunchedAtMs: record.LaunchedAtMs}, true
	case helperEventTerminated:
		return platform.AppLifecycleEvent{Kind: platform.AppTerminated, App: record.app(), LaunchedAtMs: record.LaunchedAtMs}, true
	}
	return platform.AppLifecycleEvent{}, false
}
