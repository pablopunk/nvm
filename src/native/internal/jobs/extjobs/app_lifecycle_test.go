package extjobs

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// scriptedLifecycle is a fake app lifecycle source a test feeds one event at a time.
type scriptedLifecycle struct {
	live      chan platform.AppLifecycleEvent
	delivered chan struct{}
	watches   atomic.Int32
	cancelled chan struct{}
}

func newScriptedLifecycle() *scriptedLifecycle {
	return &scriptedLifecycle{live: make(chan platform.AppLifecycleEvent), delivered: make(chan struct{}, 64), cancelled: make(chan struct{}, 8)}
}

func (s *scriptedLifecycle) Watch(ctx context.Context, changed func(platform.AppLifecycleEvent)) error {
	s.watches.Add(1)
	for {
		select {
		case event := <-s.live:
			changed(event)
			s.delivered <- struct{}{}
		case <-ctx.Done():
			s.cancelled <- struct{}{}
			return nil
		}
	}
}

// send hands one event to the running watch and waits until the adapter emitted it.
func (s *scriptedLifecycle) send(t *testing.T, kind platform.AppLifecycleKind, app platform.WindowApp) {
	t.Helper()
	select {
	case s.live <- platform.AppLifecycleEvent{Kind: kind, App: app}:
	case <-time.After(watchdog):
		t.Fatal("no watch is running")
	}
	<-s.delivered
}

func lifecycleRig(t *testing.T) (*rig, *scriptedLifecycle) {
	t.Helper()
	r := newRig(t)
	source := newScriptedLifecycle()
	r.adapter = New(context.Background(), Config{
		Host: func() Host { return r.host }, Registry: r.sched, Files: r.files, Home: homeFolder,
		AppLifecycle: source,
	})
	t.Cleanup(r.adapter.Close)
	return r, source
}

// syncDeclaring runs one reconcile of an extension that declares capabilities.
func (r *rig) syncDeclaring(capabilities []api.Capability, commands ...api.Command) {
	r.t.Helper()
	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Title: "Tasks", Commands: commands, Capabilities: capabilities})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

var desktopApps = []api.Capability{api.CapabilityDesktopApps}

func launchedCommand() api.Command {
	return backgroundCommand("opened", api.Trigger{Type: api.TriggerAppLaunched})
}

func TestABurstOfLaunchesRunsTheCommandOnceWithEveryApp(t *testing.T) {
	r, source := lifecycleRig(t)
	r.syncDeclaring(desktopApps, launchedCommand())
	if snap, ok := r.job(AppLifecycleWatchJobID); !ok || snap.Title != "App Launch Watch" {
		t.Fatalf("watch job = %+v, %v", snap, ok)
	}
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })

	source.send(t, platform.AppLaunched, platform.WindowApp{PID: 10, BundleID: "com.apple.Notes", Name: "Notes"})
	source.send(t, platform.AppLaunched, platform.WindowApp{PID: 11, BundleID: "com.apple.Safari", Name: "Safari"})
	source.send(t, platform.AppTerminated, platform.WindowApp{PID: 12, BundleID: "com.apple.Mail", Name: "Mail"})
	r.clock.AwaitTimerDueIn(defaultAppEventDebounce)
	r.clock.Advance(defaultAppEventDebounce)

	invocation := r.nextInvocation()
	launch := invocation.Launch
	if launch.Event != AppLaunchedEvent || launch.Reason != "event:"+AppLaunchedEvent || launch.Trigger == nil || launch.Trigger.Type != api.TriggerAppLaunched {
		t.Fatalf("launch = %+v", launch)
	}
	var ids []string
	for _, app := range launch.Apps {
		if app.Kind != api.AppEventLaunched || app.Handle == "" {
			t.Fatalf("app = %+v", app)
		}
		ids = append(ids, app.ID)
	}
	if !slices.Equal(ids, []string{"com.apple.Notes", "com.apple.Safari"}) {
		t.Fatalf("apps = %v, want the two launches in order and no quit", ids)
	}
	time.Sleep(20 * time.Millisecond)
	r.noInvocation()
}

func TestAppTriggersNeedTheDesktopAppsDeclaration(t *testing.T) {
	r, source := lifecycleRig(t)
	r.syncDeclaring(nil, launchedCommand())
	if _, ok := r.job(JobPrefix + extensionID + ".opened"); !ok {
		t.Fatal("a background command without its trigger lost its job")
	}
	if _, ok := r.job(AppLifecycleWatchJobID); ok {
		t.Fatal("the watch started for an extension that did not declare desktop.apps")
	}
	if snap, _ := r.job(JobPrefix + extensionID + ".opened"); len(snap.Triggers) != 0 {
		t.Fatalf("triggers = %+v, want the app trigger left out", snap.Triggers)
	}
	if source.watches.Load() != 0 {
		t.Fatal("the source was watched")
	}

	r.syncDeclaring([]api.Capability{api.CapabilitySystem}, launchedCommand())
	if _, ok := r.job(AppLifecycleWatchJobID); ok {
		t.Fatal("the broad system declaration granted the app triggers")
	}
}

func TestTheWatchStopsWhenItsLastSubscriberGoes(t *testing.T) {
	r, source := lifecycleRig(t)
	r.syncDeclaring(desktopApps, launchedCommand())
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })
	r.syncDeclaring(desktopApps)
	select {
	case <-source.cancelled:
	case <-time.After(watchdog):
		t.Fatal("the watch was not cancelled")
	}
	if _, ok := r.job(AppLifecycleWatchJobID); ok {
		t.Fatal("the watch stayed registered without a subscriber")
	}
}

func TestAProcessKeepsItsHandleFromLaunchToQuitAndHandlesStayOpaque(t *testing.T) {
	adapter := New(context.Background(), Config{})
	notes := platform.WindowApp{PID: 4242, BundleID: "com.apple.Notes", Name: "Notes"}
	launched, _ := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes})
	quit, _ := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppTerminated, App: notes})
	if launched.Handle != quit.Handle || quit.Kind != api.AppEventTerminated {
		t.Fatalf("launch %+v and quit %+v of one process disagree", launched, quit)
	}
	relaunched, _ := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: platform.WindowApp{PID: 4243, BundleID: "com.apple.Notes"}})
	if relaunched.Handle == launched.Handle {
		t.Fatal("a new process of the app kept the old handle")
	}
	otherSession, _ := New(context.Background(), Config{}).publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes})
	if otherSession.Handle == launched.Handle {
		t.Fatal("the handle means the same in another session")
	}
	if strings.Contains(launched.Handle, "4242") || strings.Contains(launched.Handle, "Notes") || !strings.HasPrefix(launched.Handle, "app_") {
		t.Fatalf("handle %q is not opaque", launched.Handle)
	}
	if _, ok := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: platform.WindowApp{PID: 9}}); ok {
		t.Fatal("an app without a bundle id or name was reported")
	}
}

func TestBurstsMergeEachEventOnceAndKeepTheNewest(t *testing.T) {
	event := func(i int) api.AppEvent {
		return api.AppEvent{Kind: api.AppEventLaunched, Handle: "app_" + strconv.Itoa(i)}
	}
	var merged any = appEvents{event(0)}
	merged = merged.(appEvents).MergeNext(appEvents{event(0), event(1)})
	if got := merged.(appEvents); len(got) != 2 {
		t.Fatalf("merged = %+v, want the repeat dropped", got)
	}
	for i := 2; i < api.MaxLaunchApps+10; i++ {
		merged = merged.(appEvents).MergeNext(appEvents{event(i)})
	}
	got := merged.(appEvents)
	if len(got) != api.MaxLaunchApps || got[len(got)-1].Handle != event(api.MaxLaunchApps+9).Handle {
		t.Fatalf("bounded burst = %d events, last %q", len(got), got[len(got)-1].Handle)
	}
}

// TestAppEventsCrossTheExtensionBoundaryWithoutAPath keeps the wire shape of an app event to its documented fields.
func TestAppEventsCrossTheExtensionBoundaryWithoutAPath(t *testing.T) {
	adapter := New(context.Background(), Config{})
	adapter.now = func() time.Time { return time.UnixMilli(1700) }
	event, _ := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: platform.WindowApp{PID: 7, BundleID: "com.apple.Notes", Name: "Notes"}})
	data, err := json.Marshal(api.Invocation{Launch: api.LaunchContext{Apps: []api.AppEvent{event}}})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Launch struct {
			Apps []map[string]any `json:"apps"`
		} `json:"launch"`
	}
	if err := json.Unmarshal(data, &wire); err != nil || len(wire.Launch.Apps) != 1 {
		t.Fatalf("wire = %s, %v", data, err)
	}
	var keys []string
	for key := range wire.Launch.Apps[0] {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"atMs", "handle", "id", "kind", "name", "pid"}) {
		t.Fatalf("app event keys = %v", keys)
	}
	var back api.Invocation
	if err := json.Unmarshal(data, &back); err != nil || back.Launch.Apps[0] != event {
		t.Fatalf("round trip = %+v, %v", back.Launch.Apps, err)
	}
}
