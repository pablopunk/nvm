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
	"github.com/pablopunk/nvm/native/internal/jobs"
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
	for _, app := range launch.AppEvents {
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
	first := platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes, Incarnation: "run-a-1"}
	reused := platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes, Incarnation: "run-b-1"}
	firstQuit := platform.AppLifecycleEvent{Kind: platform.AppTerminated, App: notes, Incarnation: "run-a-1"}
	a, _ := adapter.publicAppEvent(first)
	b, _ := adapter.publicAppEvent(reused)
	c, _ := adapter.publicAppEvent(firstQuit)
	if a.Handle == b.Handle || a.Handle != c.Handle {
		t.Fatalf("handles %q, %q, %q: two processes that reused pid and bundle must differ, and a quit must match its launch", a.Handle, b.Handle, c.Handle)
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

func TestBurstsMergeEachEventOnceInSourceOrderAndKeepTheNewest(t *testing.T) {
	event := func(seq int) appEvents {
		return appEvents{{seq: uint64(seq), event: api.AppEvent{Kind: api.AppEventLaunched, Handle: "app_" + strconv.Itoa(seq)}}}
	}
	var merged any = event(2)
	merged = merged.(appEvents).MergeNext(append(event(1), event(2)...))
	if got := launchApps(jobs.Payload{appEventsPayloadKey: merged}); len(got) != 2 || got[0].Handle != "app_1" {
		t.Fatalf("merged = %+v, want the repeat dropped and the earlier observation first", got)
	}
	for seq := api.MaxLaunchApps + 9; seq >= 3; seq-- {
		merged = merged.(appEvents).MergeNext(event(seq))
	}
	got := launchApps(jobs.Payload{appEventsPayloadKey: merged})
	if len(got) != api.MaxLaunchApps || got[0].Handle != "app_10" || got[len(got)-1].Handle != "app_"+strconv.Itoa(api.MaxLaunchApps+9) {
		t.Fatalf("bounded burst = %d events from %q to %q, want the newest by source order", len(got), got[0].Handle, got[len(got)-1].Handle)
	}
}

// TestAppEventsCrossTheExtensionBoundaryWithoutAPath keeps the wire shape of an app event to its documented fields.
func TestAppEventsCrossTheExtensionBoundaryWithoutAPath(t *testing.T) {
	adapter := New(context.Background(), Config{})
	adapter.now = func() time.Time { return time.UnixMilli(1700) }
	event, _ := adapter.publicAppEvent(platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: platform.WindowApp{PID: 7, BundleID: "com.apple.Notes", Name: "Notes"}})
	data, err := json.Marshal(api.Invocation{Launch: api.LaunchContext{AppEvents: []api.AppEvent{event}}})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Launch struct {
			AppEvents []map[string]any `json:"appEvents"`
		} `json:"launch"`
	}
	if err := json.Unmarshal(data, &wire); err != nil || len(wire.Launch.AppEvents) != 1 {
		t.Fatalf("wire = %s, %v", data, err)
	}
	var keys []string
	for key := range wire.Launch.AppEvents[0] {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"atMs", "handle", "id", "kind", "name", "pid"}) {
		t.Fatalf("app event keys = %v", keys)
	}
	var back api.Invocation
	if err := json.Unmarshal(data, &back); err != nil || back.Launch.AppEvents[0] != event {
		t.Fatalf("round trip = %+v, %v", back.Launch.AppEvents, err)
	}
}

// TestLaunchesAndQuitsReachABusyCommandInTheOrderTheyHappened holds the command in a run while a quit and then a
// launch arrive for its two triggers, and checks that the next run lists them in the order the source saw them.
func TestLaunchesAndQuitsReachABusyCommandInTheOrderTheyHappened(t *testing.T) {
	r, source := lifecycleRig(t)
	both := backgroundCommand("apps", api.Trigger{Type: api.TriggerAppLaunched, DebounceMs: 3000}, api.Trigger{Type: api.TriggerAppTerminated, DebounceMs: 1000})
	r.syncDeclaring(desktopApps, both)
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })
	release := make(chan struct{})
	r.host.mu.Lock()
	r.host.admit = func(manager.CommandTarget) error { <-release; return nil }
	r.host.mu.Unlock()

	source.send(t, platform.AppLaunched, platform.WindowApp{PID: 1, BundleID: "first"})
	r.clock.AwaitTimerDueIn(3 * time.Second)
	r.clock.Advance(3 * time.Second)
	waitUntil(t, "the blocked run", func() bool { snap, _ := r.job(JobPrefix + extensionID + ".apps"); return snap.Running })

	source.send(t, platform.AppLaunched, platform.WindowApp{PID: 2, BundleID: "launched-second"})
	source.send(t, platform.AppTerminated, platform.WindowApp{PID: 1, BundleID: "first"})
	job := JobPrefix + extensionID + ".apps"
	r.clock.AwaitTimerDueIn(time.Second)
	r.clock.Advance(time.Second)
	waitUntil(t, "the quit queued", func() bool { snap, _ := r.job(job); return snap.QueuedReason == "event:"+AppTerminatedEvent })
	r.clock.AwaitTimerDueIn(2 * time.Second)
	r.clock.Advance(2 * time.Second)
	waitUntil(t, "the launch merged", func() bool { snap, _ := r.job(job); return snap.QueuedReason == "event:"+AppLaunchedEvent })
	close(release)

	r.nextInvocation()
	var order []string
	for _, app := range r.nextInvocation().Launch.AppEvents {
		order = append(order, string(app.Kind)+":"+app.ID)
	}
	if !slices.Equal(order, []string{"launched:launched-second", "terminated:first"}) {
		t.Fatalf("apps = %v, want the launch the source saw first before the quit", order)
	}
}

// TestAReplacedExtensionDoesNotGetTheAppEventsOfTheOneItReplaced keeps the job of an extension whose replacement is
// still starting, sends an app event, and checks that the run is refused for the replacement and skipped, and that
// the replacement's answer without desktop.apps then drops the trigger and stops the watch.
func TestAReplacedExtensionDoesNotGetTheAppEventsOfTheOneItReplaced(t *testing.T) {
	r, source := lifecycleRig(t)
	original := new(byte)
	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Origin: original, Capabilities: desktopApps, Commands: []api.Command{launchedCommand()}})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })

	replacement := new(byte)
	r.host.mu.Lock()
	r.host.admit = func(target manager.CommandTarget) error {
		if target.Origin != replacement {
			return manager.ErrStaleCommandTarget
		}
		return nil
	}
	r.host.mu.Unlock()
	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Origin: replacement, Pending: true})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	source.send(t, platform.AppLaunched, platform.WindowApp{PID: 3, BundleID: "com.apple.Notes"})
	r.clock.AwaitTimerDueIn(defaultAppEventDebounce)
	r.clock.Advance(defaultAppEventDebounce)
	job := JobPrefix + extensionID + ".opened"
	waitUntil(t, "the refused run", func() bool {
		snap, _ := r.job(job)
		return len(snap.History) > 0 && snap.History[0].Outcome == jobs.OutcomeSkipped
	})
	r.noInvocation()

	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Origin: replacement, Commands: []api.Command{launchedCommand()}})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if snap, _ := r.job(job); len(snap.Triggers) != 0 {
		t.Fatalf("the replacement without desktop.apps kept %+v", snap.Triggers)
	}
	select {
	case <-source.cancelled:
	case <-time.After(watchdog):
		t.Fatal("the watch kept running for a replacement that cannot receive app events")
	}
}

// TestAppTriggersAreLeftOutWhereTheSystemCannotReportApps runs on an adapter without a lifecycle source, as on Linux
// and Windows: the app trigger is not mapped, while the command's other trigger still is.
func TestAppTriggersAreLeftOutWhereTheSystemCannotReportApps(t *testing.T) {
	r := newRig(t)
	command := viewCommand("mixed", api.Trigger{Type: api.TriggerAppLaunched}, api.Trigger{Type: api.TriggerWake})
	r.syncDeclaring(desktopApps, command)
	snap, ok := r.job(JobPrefix + extensionID + ".mixed")
	if !ok || len(snap.Triggers) != 1 || snap.Triggers[0].Event != jobs.EventWake {
		t.Fatalf("job = %+v, %v, want only the wake trigger", snap.Triggers, ok)
	}
	if _, ok := r.job(AppLifecycleWatchJobID); ok {
		t.Fatal("a watch was registered without a source")
	}
	if !slices.Equal(triggerGate{granted: map[api.Capability]bool{api.CapabilityDesktopApps: true}}.requiredBy(command.Triggers), nil) {
		t.Fatal("a trigger left out still requires a capability")
	}
}
