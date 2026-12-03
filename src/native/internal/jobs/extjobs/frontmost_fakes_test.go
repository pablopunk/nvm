package extjobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
