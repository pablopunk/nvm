package extjobs

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// AppLifecycleWatchJobID is the host job that watches apps start and quit. It is registered only while an enabled
// extension job runs on app.launched or app.terminated, and shares the platform's workspace observer with the
// frontmost watch.
const AppLifecycleWatchJobID = "apps.lifecycle.watch"

// appEventsPayloadKey carries the apps of an app.launched or app.terminated event, as appEvents, into the run.
const appEventsPayloadKey = "apps"

// defaultAppEventDebounce is the quiet period of an app trigger that sets none, so a burst such as the apps that
// open at login runs a command once.
const defaultAppEventDebounce = time.Second

// appHandleBytes is the length of an app handle's digest, before hex.
const appHandleBytes = 12

var errAppLifecycleSourceEnded = errors.New("the app lifecycle source stopped")

// appLifecycleWatchDefinition is the continuous job that follows apps starting and quitting and emits app.launched and
// app.terminated.
func (a *Adapter) appLifecycleWatchDefinition() jobs.Definition {
	return sourceWatchDefinition(AppLifecycleWatchJobID, "App Launch Watch", a.watchAppLifecycle)
}

// syncAppLifecycleWatch registers the watch while a runnable job listens and removes it when none does.
func (a *Adapter) syncAppLifecycleWatch(wanted bool) {
	if a.cfg.AppLifecycle == nil {
		return
	}
	a.syncSourceWatch(&a.appsWatching, wanted, a.appLifecycleWatchDefinition, nil)
}

// watchAppLifecycle follows the source until ctx ends. It returns nil when ctx ended and why the source stopped
// otherwise.
func (a *Adapter) watchAppLifecycle(ctx context.Context) error {
	err := a.cfg.AppLifecycle.Watch(ctx, func(event platform.AppLifecycleEvent) { a.emitAppLifecycle(ctx, event) })
	return sourceStopReason(ctx, err, errAppLifecycleSourceEnded)
}

// emitAppLifecycle emits one app that started or quit, with its public identity, to the jobs that listen. An app
// without a bundle id or a name is skipped: nothing could tell it from another.
func (a *Adapter) emitAppLifecycle(ctx context.Context, event platform.AppLifecycleEvent) {
	appEvent, ok := a.publicAppEvent(event)
	if !ok {
		return
	}
	name := AppLaunchedEvent
	if event.Kind == platform.AppTerminated {
		name = AppTerminatedEvent
	}
	a.cfg.Registry.EmitFor(ctx, name, jobs.Payload{appEventsPayloadKey: appEvents{appEvent}})
}

// publicAppEvent is what an extension learns of one app event: kind, bundle id, name, process id and the opaque
// handle. It never carries a path.
func (a *Adapter) publicAppEvent(event platform.AppLifecycleEvent) (api.AppEvent, bool) {
	app := event.App
	if app.BundleID == "" && app.Name == "" {
		return api.AppEvent{}, false
	}
	kind := api.AppEventLaunched
	if event.Kind == platform.AppTerminated {
		kind = api.AppEventTerminated
	}
	return api.AppEvent{
		Kind:   kind,
		ID:     app.BundleID,
		Name:   app.Name,
		PID:    app.PID,
		Handle: a.appHandle(app),
		AtMs:   a.now().UnixMilli(),
	}, true
}

// appHandle names one app process for this session: a keyed digest of its process id and bundle id (or name), so the
// launch and the quit of a process agree, and the key, made fresh for each adapter, keeps it from meaning anything
// in another session.
func (a *Adapter) appHandle(app platform.WindowApp) string {
	identity := app.BundleID
	if identity == "" {
		identity = "name:" + app.Name
	}
	mac := hmac.New(sha256.New, a.appHandleKey)
	mac.Write([]byte(strconv.Itoa(app.PID) + "\x00" + identity))
	return "app_" + hex.EncodeToString(mac.Sum(nil)[:appHandleBytes])
}

// newAppHandleKey is the secret of one session's app handles.
func newAppHandleKey() []byte {
	key := make([]byte, sha256.Size)
	_, _ = rand.Read(key)
	return key
}

// appEvents is the apps of one or more app events. In a burst it merges with the next event's apps: each event once,
// oldest first, at most api.MaxLaunchApps, the newest kept.
type appEvents []api.AppEvent

// MergeNext implements jobs.MergingPayloadValue.
func (e appEvents) MergeNext(next any) any {
	later, _ := next.(appEvents)
	seen := map[string]bool{}
	merged := make(appEvents, 0, len(e)+len(later))
	for _, event := range append(append(appEvents{}, e...), later...) {
		key := string(event.Kind) + "\x00" + event.Handle
		if !seen[key] {
			seen[key] = true
			merged = append(merged, event)
		}
	}
	if len(merged) > api.MaxLaunchApps {
		merged = merged[len(merged)-api.MaxLaunchApps:]
	}
	return merged
}

// launchApps is the apps a run's payload carries, for its launch context.
func launchApps(payload jobs.Payload) []api.AppEvent {
	events, _ := payload[appEventsPayloadKey].(appEvents)
	return events
}
