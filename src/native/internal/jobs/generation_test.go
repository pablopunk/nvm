package jobs

import (
	"errors"
	"testing"
	"time"
)

// failOnce starts a continuous job whose first run fails, and waits until its retry is armed.
func failOnce(t *testing.T, h *harness, run *blockingRun) {
	t.Helper()
	run.failures <- errors.New("source stopped")
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "first run")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
}

func TestReenablingDuringBackoffRestartsTheContinuousJob(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)

	if err := h.sched.SetEnabled("watch", false); err != nil {
		t.Fatal(err)
	}
	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "restart after the backoff")
}

func TestReregisteringDuringBackoffKeepsTheNewRetry(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)

	h.sched.Unregister("watch")
	failOnce(t, h, run)
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "retry of the new registration")
}

func TestAStaleRetryNeitherRunsTheJobNorClearsTheNewRetry(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)
	stale := h.installedGeneration("watch")

	if err := h.sched.SetEnabled("watch", false); err != nil {
		t.Fatal(err)
	}
	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	current := h.installedGeneration("watch")
	h.sched.startForGeneration("watch", stale, ReasonRetry, nil)
	h.sched.mu.Lock()
	armed := current.retryArmed
	h.sched.mu.Unlock()
	if !armed || current == stale {
		t.Fatalf("new generation retry armed %v; generations equal %v", armed, current == stale)
	}
	select {
	case <-run.started:
		t.Fatal("a stale generation started the job")
	case <-time.After(20 * time.Millisecond):
	}
}
