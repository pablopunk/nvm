package extjobs

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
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
	observed := observedAppEvent{seq: a.appEventSeq.Add(1), event: appEvent}
	a.cfg.Registry.EmitFor(ctx, name, jobs.Payload{appEventsPayloadKey: appEvents{observed}})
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
		Handle: a.appHandle(event),
		AtMs:   a.now().UnixMilli(),
	}, true
}

// appHandle names one app process for this session: a keyed digest of its process id, the source's incarnation and
// bundle id (or name), so the launch and the quit of a process agree while a later process that reuses the ID differs, and the key,
// made fresh for each adapter, keeps it from meaning anything in another session.
func (a *Adapter) appHandle(event platform.AppLifecycleEvent) string {
	app := event.App
	identity := app.BundleID
	if identity == "" {
		identity = "name:" + app.Name
	}
	mac := hmac.New(sha256.New, a.appHandleKey)
	mac.Write([]byte(strconv.Itoa(app.PID) + "\x00" + strconv.FormatUint(event.Incarnation, 10) + "\x00" + identity))
	return "app_" + hex.EncodeToString(mac.Sum(nil)[:appHandleBytes])
}

// newAppHandleKey is the secret of one session's app handles.
func newAppHandleKey() []byte {
	key := make([]byte, sha256.Size)
	_, _ = rand.Read(key)
	return key
}

// observedAppEvent is an app event with the order the source reported it in. Events of different triggers reach a
// busy job in the order their quiet periods end, so the merge orders by seq, not by arrival.
type observedAppEvent struct {
	seq   uint64
	event api.AppEvent
}

// appEvents is the apps of one or more app events. In a burst it merges with the next event's apps: each event once,
// in the order the source saw them, at most api.MaxLaunchApps, the newest kept.
type appEvents []observedAppEvent

// MergeNext implements jobs.MergingPayloadValue.
func (e appEvents) MergeNext(next any) any {
	later, _ := next.(appEvents)
	seen := map[uint64]bool{}
	merged := make(appEvents, 0, len(e)+len(later))
	for _, observed := range append(append(appEvents{}, e...), later...) {
		if !seen[observed.seq] {
			seen[observed.seq] = true
			merged = append(merged, observed)
		}
	}
	slices.SortFunc(merged, func(x, y observedAppEvent) int { return cmp.Compare(x.seq, y.seq) })
	if len(merged) > api.MaxLaunchApps {
		merged = merged[len(merged)-api.MaxLaunchApps:]
	}
	return merged
}

// launchApps is the apps a run's payload carries, for its launch context, in the order the source saw them.
func launchApps(payload jobs.Payload) []api.AppEvent {
	observed, _ := payload[appEventsPayloadKey].(appEvents)
	if len(observed) == 0 {
		return nil
	}
	events := make([]api.AppEvent, 0, len(observed))
	for _, entry := range observed {
		events = append(events, entry.event)
	}
	return events
}
