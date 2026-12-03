package toolservers

import (
	"sync"
	"time"
)

// Teardown bounds. A session's end includes stopping its process group (terminate, then kill), so it is bounded but
// not instant; quit waits for every teardown still running, up to quitWait.
const (
	sessionEndWait = 10 * time.Second
	quitWait       = 15 * time.Second
)

// teardownTracker counts teardowns that are still running: generations being stopped by a retirement, an idle sweep or
// a startup that was retired while it ran. Quit waits until the count is zero.
type teardownTracker struct {
	mu      sync.Mutex
	running int
	drained chan struct{}
}

func (t *teardownTracker) begin() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running == 0 {
		t.drained = make(chan struct{})
	}
	t.running++
}

func (t *teardownTracker) end() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.running--
	if t.running == 0 {
		close(t.drained)
	}
}

// wait returns once no teardown runs, or after timeout, reporting whether all ended.
func (t *teardownTracker) wait(timeout time.Duration) bool {
	t.mu.Lock()
	if t.running == 0 {
		t.mu.Unlock()
		return true
	}
	drained := t.drained
	t.mu.Unlock()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-drained:
		return true
	case <-timer.C:
		return false
	}
}

// tracked counts teardown as running from now until it returns.
func (t *teardownTracker) tracked(teardown func()) func() {
	t.begin()
	return func() {
		defer t.end()
		teardown()
	}
}

// waitForSessionEnd waits until a closed session's connection is gone and, for a local program, its process group has
// stopped.
func waitForSessionEnd(session toolSession) {
	timer := time.NewTimer(sessionEndWait)
	defer timer.Stop()
	select {
	case <-session.ended():
	case <-timer.C:
	}
}
