package extjobs

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// recordingRegistry keeps what the adapter registers, removes and emits, without running any job.
type recordingRegistry struct {
	mu           sync.Mutex
	registered   []string
	unregistered []string
	emitted      []string
	// refuseEmits makes EmitFor refuse, as the scheduler does for a run cancelled after its last check.
	refuseEmits atomic.Bool
}

func (r *recordingRegistry) Register(def jobs.Definition) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registered = append(r.registered, def.ID)
	return nil
}

func (r *recordingRegistry) Unregister(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.unregistered = append(r.unregistered, id)
}

func (r *recordingRegistry) Snapshot() []jobs.Snapshot { return nil }

func (r *recordingRegistry) Emit(event string, _ jobs.Payload) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.emitted = append(r.emitted, event)
}

func (r *recordingRegistry) EmitFor(ctx context.Context, event string, payload jobs.Payload) bool {
	if ctx.Err() != nil || r.refuseEmits.Load() {
		return false
	}
	r.Emit(event, payload)
	return true
}

// frontmostSession is what one Watch of the scripted source reports: its apps, then the error it stops with after
// ran has passed, or nothing until it is cancelled when stop is nil.
type frontmostSession struct {
	apps []platform.WindowApp
	ran  time.Duration
	stop error
}

// scriptedFrontmost is a fake event stream. Each Watch takes the next session, as a restarted helper would.
type scriptedFrontmost struct {
	clock     *fake.Clock
	sessions  chan frontmostSession
	live      chan platform.WindowApp
	watches   atomic.Int32
	cancelled chan struct{}
	// exitAfterCancel, when set, holds a cancelled watch until it is closed, as a slow helper exit would.
	exitAfterCancel chan struct{}
}

func newScriptedFrontmost(clock *fake.Clock, sessions ...frontmostSession) *scriptedFrontmost {
	s := &scriptedFrontmost{clock: clock, sessions: make(chan frontmostSession, 8), live: make(chan platform.WindowApp, 8), cancelled: make(chan struct{}, 8)}
	for _, session := range sessions {
		s.sessions <- session
	}
	return s
}

func (s *scriptedFrontmost) Watch(ctx context.Context, changed func(platform.WindowApp)) error {
	s.watches.Add(1)
	select {
	case session := <-s.sessions:
		for _, app := range session.apps {
			changed(app)
		}
		if session.stop != nil {
			s.clock.Advance(session.ran)
			return session.stop
		}
	case <-ctx.Done():
		return s.exitCancelled()
	}
	for {
		select {
		case app := <-s.live:
			changed(app)
		case <-ctx.Done():
			return s.exitCancelled()
		}
	}
}

func (s *scriptedFrontmost) exitCancelled() error {
	s.cancelled <- struct{}{}
	if s.exitAfterCancel != nil {
		<-s.exitAfterCancel
	}
	return nil
}

func (s *scriptedFrontmost) awaitCancel(t *testing.T) {
	t.Helper()
	select {
	case <-s.cancelled:
	case <-time.After(watchdog):
		t.Fatal("the watch was not cancelled")
	}
}

func apps(bundleIDs ...string) []platform.WindowApp {
	out := make([]platform.WindowApp, 0, len(bundleIDs))
	for _, id := range bundleIDs {
		out = append(out, platform.WindowApp{BundleID: id})
	}
	return out
}

func newWatchAdapter(reg *recordingRegistry, source *scriptedFrontmost) *Adapter {
	return New(context.Background(), Config{Registry: reg, FrontmostChanges: source})
}

func TestWatchEmitsTheFirstAppThenOnceForEachChange(t *testing.T) {
	reg := &recordingRegistry{}
	source := newScriptedFrontmost(fake.NewClock(), frontmostSession{apps: apps("com.apple.Notes", "com.apple.Notes", "com.apple.Safari", "com.apple.Safari", "com.apple.Notes"), stop: errors.New("helper crashed")})
	err := newWatchAdapter(reg, source).watchFrontmost(context.Background())
	if err == nil {
		t.Fatal("a quick stop of the source did not fail the run")
	}
	if !slices.Equal(reg.emitted, []string{FrontmostChangedEvent, FrontmostChangedEvent, FrontmostChangedEvent}) {
		t.Fatalf("emitted %v, want one event per change", reg.emitted)
	}
}

func TestAppsWithoutIdentityAreSkipped(t *testing.T) {
	reg := &recordingRegistry{}
	source := newScriptedFrontmost(fake.NewClock(), frontmostSession{apps: []platform.WindowApp{{PID: 4}, {Name: "Finder"}, {Name: "Finder", PID: 9}}, stop: errors.New("stop")})
	_ = newWatchAdapter(reg, source).watchFrontmost(context.Background())
	if len(reg.emitted) != 1 {
		t.Fatalf("emitted %v, want only the named app", reg.emitted)
	}
}

func TestARestartedSourceDoesNotRepeatTheFrontApp(t *testing.T) {
	reg := &recordingRegistry{}
	source := newScriptedFrontmost(fake.NewClock(),
		frontmostSession{apps: apps("com.apple.Notes"), stop: errors.New("helper crashed")},
		frontmostSession{apps: apps("com.apple.Notes", "com.apple.Safari"), stop: errors.New("helper crashed")},
	)
	adapter := newWatchAdapter(reg, source)
	_ = adapter.watchFrontmost(context.Background())
	_ = adapter.watchFrontmost(context.Background())
	if len(reg.emitted) != 2 {
		t.Fatalf("emitted %v, want Notes then Safari", reg.emitted)
	}
}

func TestNoWatchWithoutAPlatformSource(t *testing.T) {
	reg := &recordingRegistry{}
	New(context.Background(), Config{Registry: reg}).syncFrontmostWatch(true)
	if len(reg.registered) != 0 {
		t.Fatalf("registered %v without a source", reg.registered)
	}
}

// frontmostRig is the trigger rig with a scripted frontmost source.
func frontmostRig(t *testing.T, sessions ...frontmostSession) (*rig, *scriptedFrontmost) {
	t.Helper()
	r := newRig(t)
	source := newScriptedFrontmost(r.clock, sessions...)
	r.adapter = New(context.Background(), Config{
		Host: func() Host { return r.host }, Registry: r.sched, Files: r.files, Home: homeFolder,
		FrontmostChanges: source,
	})
	t.Cleanup(r.adapter.Close)
	return r, source
}

func frontmostCommand() api.Command {
	return backgroundCommand("switched", api.Trigger{Type: api.TriggerAppFrontmostChange})
}

func TestWatchRunsOnlyWhileARunnableJobListens(t *testing.T) {
	r, source := frontmostRig(t, frontmostSession{apps: apps("com.apple.Notes")})
	subscriber := JobPrefix + extensionID + ".switched"

	r.sync(frontmostCommand())
	if snap, ok := r.job(FrontmostWatchJobID); !ok || snap.Title != "Frontmost App Watch" {
		t.Fatalf("watch job = %+v, %v", snap, ok)
	}
	r.nextInvocation()

	if err := r.sched.SetEnabled(subscriber, false); err != nil {
		t.Fatal(err)
	}
	r.sync(frontmostCommand())
	source.awaitCancel(t)
	if _, ok := r.job(FrontmostWatchJobID); ok {
		t.Fatal("the watch stayed registered with its only subscriber off")
	}

	source.sessions <- frontmostSession{apps: apps("com.apple.Notes")}
	if err := r.sched.SetEnabled(subscriber, true); err != nil {
		t.Fatal(err)
	}
	r.sync(frontmostCommand())
	r.nextInvocation()
	time.Sleep(20 * time.Millisecond)
	r.noInvocation()
	if got := source.watches.Load(); got != 2 {
		t.Fatalf("watched %d times, want 2", got)
	}
}

func TestTurningTheWatchOffStopsItAndTheSyncKeepsItOff(t *testing.T) {
	r, source := frontmostRig(t)
	r.sync(frontmostCommand())
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })

	if err := r.sched.SetEnabled(FrontmostWatchJobID, false); err != nil {
		t.Fatal(err)
	}
	source.awaitCancel(t)
	r.sync(frontmostCommand())
	time.Sleep(20 * time.Millisecond)
	if snap, _ := r.job(FrontmostWatchJobID); snap.Enabled || source.watches.Load() != 1 {
		t.Fatalf("watch enabled %v after %d watches, want it to stay off", snap.Enabled, source.watches.Load())
	}
}

func TestACrashedWatchRestartsAfterItsBackoff(t *testing.T) {
	r, source := frontmostRig(t, frontmostSession{stop: errors.New("helper crashed")})
	r.sync(frontmostCommand())
	waitUntil(t, "the failed run", func() bool {
		snap, _ := r.job(FrontmostWatchJobID)
		return snap.Status == jobs.StatusBackingOff
	})
	r.clock.AwaitTimerDueIn(frontmostRestartFirst)
	r.clock.Advance(frontmostRestartFirst)
	waitUntil(t, "the restart", func() bool { return source.watches.Load() == 2 })
	if snap, _ := r.job(FrontmostWatchJobID); snap.LastError != "helper crashed" {
		t.Fatalf("last error %q, want the helper's", snap.LastError)
	}
}

func TestResubscribingBeforeTheOldWatchExitsKeepsTheNewWatch(t *testing.T) {
	r, source := frontmostRig(t, frontmostSession{apps: apps("com.apple.Notes")})
	source.exitAfterCancel = make(chan struct{})
	subscriber := JobPrefix + extensionID + ".switched"
	r.sync(frontmostCommand())
	r.nextInvocation()

	if err := r.sched.SetEnabled(subscriber, false); err != nil {
		t.Fatal(err)
	}
	r.sync(frontmostCommand())
	source.awaitCancel(t)
	source.sessions <- frontmostSession{apps: apps("com.apple.Notes")}
	if err := r.sched.SetEnabled(subscriber, true); err != nil {
		t.Fatal(err)
	}
	r.sync(frontmostCommand())
	r.nextInvocation()

	close(source.exitAfterCancel)
	time.Sleep(20 * time.Millisecond)
	source.live <- platform.WindowApp{BundleID: "com.apple.Safari"}
	r.nextInvocation()
	if snap, _ := r.job(FrontmostWatchJobID); !snap.Running {
		t.Fatalf("the new watch stopped: %+v", snap)
	}
}

func TestAReloadingExtensionKeepsItsJobsAndTheWatch(t *testing.T) {
	r, source := frontmostRig(t)
	r.sync(frontmostCommand())
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })

	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Pending: true})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.job(JobPrefix + extensionID + ".switched"); !ok {
		t.Fatal("a reload removed the command's job")
	}
	if _, ok := r.job(FrontmostWatchJobID); !ok {
		t.Fatal("a reload stopped the watch")
	}
	select {
	case <-source.cancelled:
		t.Fatal("a reload cancelled the watch")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestACancelledWatchEmitsNothingAndKeepsTheLastApp(t *testing.T) {
	reg := &recordingRegistry{}
	adapter := newWatchAdapter(reg, newScriptedFrontmost(fake.NewClock()))
	ctx, cancel := context.WithCancel(context.Background())
	adapter.emitWhenFrontmostChanged(ctx, platform.WindowApp{BundleID: "com.apple.Notes"})
	cancel()
	adapter.emitWhenFrontmostChanged(ctx, platform.WindowApp{BundleID: "com.apple.Safari"})
	if len(reg.emitted) != 1 || adapter.frontmostLast != "com.apple.Notes" {
		t.Fatalf("emitted %v, last %q: a cancelled watch emitted", reg.emitted, adapter.frontmostLast)
	}
}

func TestARefusedEmitDoesNotHideTheSameAppFromTheNextSubscription(t *testing.T) {
	reg := &recordingRegistry{}
	adapter := newWatchAdapter(reg, newScriptedFrontmost(fake.NewClock()))
	reg.refuseEmits.Store(true)
	adapter.emitWhenFrontmostChanged(context.Background(), platform.WindowApp{BundleID: "com.apple.Notes"})
	reg.refuseEmits.Store(false)
	adapter.emitWhenFrontmostChanged(context.Background(), platform.WindowApp{BundleID: "com.apple.Notes"})
	if len(reg.emitted) != 1 || adapter.frontmostLast != "com.apple.Notes" {
		t.Fatalf("emitted %v, last %q: the refused emit hid the app", reg.emitted, adapter.frontmostLast)
	}
}

func TestABrokenExtensionStopsTheWatchAndAFixedOneResumesIt(t *testing.T) {
	r, source := frontmostRig(t, frontmostSession{apps: apps("com.apple.Notes")})
	subscriber := JobPrefix + extensionID + ".switched"
	r.sync(frontmostCommand())
	r.nextInvocation()

	r.host.setCommands(manager.CommandResult{ExtensionID: extensionID, Failure: &api.Failure{Code: api.CodeInternal, Message: "crashed"}})
	if err := r.adapter.reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	source.awaitCancel(t)
	if _, ok := r.job(subscriber); !ok {
		t.Fatal("the broken extension lost its job")
	}
	if _, ok := r.job(FrontmostWatchJobID); ok {
		t.Fatal("a broken extension kept the watch running")
	}

	source.sessions <- frontmostSession{apps: apps("com.apple.Notes")}
	r.sync(frontmostCommand())
	r.nextInvocation()
	if got := source.watches.Load(); got != 2 {
		t.Fatalf("watched %d times, want a fresh watch after the fix", got)
	}
}

func TestRemovingTheFrontmostCommandStopsTheWatch(t *testing.T) {
	r, source := frontmostRig(t)
	other := backgroundCommand("fetch")
	r.sync(frontmostCommand(), other)
	waitUntil(t, "the watch", func() bool { return source.watches.Load() == 1 })

	r.sync(other)
	source.awaitCancel(t)
	if _, ok := r.job(JobPrefix + extensionID + ".switched"); ok {
		t.Fatal("the removed command kept its job")
	}
	if _, ok := r.job(FrontmostWatchJobID); ok {
		t.Fatal("the watch stayed registered without a subscriber")
	}
	if _, ok := r.job(JobPrefix + extensionID + ".fetch"); !ok {
		t.Fatal("the remaining command lost its job")
	}
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(watchdog)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFrontmostTriggerMapsToTheChangeEvent(t *testing.T) {
	command := viewCommand("switched", api.Trigger{Type: api.TriggerAppFrontmostChange})
	p, ok := planFor(extensionID, command, "/home/acme")
	if !ok || len(p.def.Triggers) != 1 || p.def.Triggers[0].Event != FrontmostChangedEvent {
		t.Fatalf("plan = %+v, ok %v", p.def.Triggers, ok)
	}
}
